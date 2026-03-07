package dnsroute

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hoaxisr/awg-manager/internal/tunnel/ndms"
)

// --- Target state types (what we WANT on the router) ---

type targetGroup struct {
	name     string
	includes []string
	excludes []string
	subnets  []string
}

type targetRoute struct {
	group    string
	iface    string
	fallback string
}

type targetState struct {
	groups []targetGroup
	routes []targetRoute
}

// --- Current state types (what the router HAS) ---

type currentGroupData struct {
	includes []string
	excludes []string
}

type currentState struct {
	groups map[string]currentGroupData
	routes []currentRoute
}

type currentRoute struct {
	group    string
	iface    string
	fallback string
}

// reconcile is the main entry point: reads desired and actual state, computes diff, applies.
func (s *ServiceImpl) reconcile(ctx context.Context) error {
	data := s.store.GetCached()
	if data == nil {
		return nil
	}

	target := buildTargetState(data)

	allGroups, err := s.ndms.ShowObjectGroupFQDN(ctx)
	if err != nil {
		s.logError("reconcile", "", "Failed to read object-groups", err.Error())
		return fmt.Errorf("show object-group fqdn: %w", err)
	}

	allRoutes, err := s.ndms.ShowDnsProxyRoute(ctx)
	if err != nil {
		s.logError("reconcile", "", "Failed to read dns-proxy routes", err.Error())
		return fmt.Errorf("show dns-proxy route: %w", err)
	}

	current := filterAWGState(allGroups, allRoutes)

	phases := computeDiff(current, target)

	totalCmds := 0
	for _, p := range phases {
		totalCmds += len(p)
	}
	if totalCmds == 0 {
		return nil
	}

	s.logInfo("reconcile", "", fmt.Sprintf("Applying %d commands in %d phases", totalCmds, len(phases)))

	if err := s.applyCommands(ctx, phases); err != nil {
		s.logError("reconcile", "", "Failed to apply commands", err.Error())
		return fmt.Errorf("apply commands: %w", err)
	}

	if err := s.ndms.Save(ctx); err != nil {
		s.logError("reconcile", "", "Failed to save config", err.Error())
		return fmt.Errorf("save config: %w", err)
	}

	s.logInfo("reconcile", "", fmt.Sprintf("Applied %d commands in %d phases", totalCmds, len(phases)))
	return nil
}

// buildTargetState converts stored domain lists into the desired router state.
func buildTargetState(data *StoreData) targetState {
	var ts targetState

	for _, list := range data.Lists {
		if !list.Enabled {
			continue
		}
		if len(list.Domains) == 0 && len(list.Subnets) == 0 {
			continue
		}

		chunks := chunkDomains(list.Domains, MaxDomainsPerGroup)
		// Ensure at least one group even if Domains is empty but Subnets is not.
		if len(chunks) == 0 {
			chunks = [][]string{{}}
		}

		for i, chunk := range chunks {
			groupName := fmt.Sprintf("%s%s_%d", GroupPrefix, list.ID, i+1)

			g := targetGroup{
				name:     groupName,
				includes: chunk,
			}

			// Excludes and subnets go into the first group only.
			if i == 0 {
				g.excludes = list.Excludes
				g.subnets = list.Subnets
			}

			ts.groups = append(ts.groups, g)

			// Every group gets the same route targets.
			for _, rt := range list.Routes {
				ts.routes = append(ts.routes, targetRoute{
					group:    groupName,
					iface:    rt.Interface,
					fallback: rt.Fallback,
				})
			}
		}
	}

	return ts
}

// chunkDomains splits a domain slice into chunks of at most maxSize.
func chunkDomains(domains []string, maxSize int) [][]string {
	if len(domains) == 0 {
		return nil
	}
	var chunks [][]string
	for i := 0; i < len(domains); i += maxSize {
		end := i + maxSize
		if end > len(domains) {
			end = len(domains)
		}
		chunks = append(chunks, domains[i:end])
	}
	return chunks
}

// filterAWGState extracts only AWG_* groups and their routes from the full router state.
func filterAWGState(groups []ndms.ObjectGroupFQDN, routes []ndms.DnsProxyRoute) currentState {
	cs := currentState{
		groups: make(map[string]currentGroupData),
	}

	for _, g := range groups {
		if !strings.HasPrefix(g.Name, GroupPrefix) {
			continue
		}
		cs.groups[g.Name] = currentGroupData{
			includes: g.Includes,
			excludes: g.Excludes,
		}
	}

	for _, r := range routes {
		if !strings.HasPrefix(r.Group, GroupPrefix) {
			continue
		}
		var fallback string
		if r.Reject {
			fallback = "reject"
		}
		cs.routes = append(cs.routes, currentRoute{
			group:    r.Group,
			iface:    r.Interface,
			fallback: fallback,
		})
	}

	return cs
}

// computeDiff returns phases of context-based CLI commands that transform current into target.
// Each phase is a self-contained RCI batch (maintains its own CLI context).
// Order: delete stale routes → delete stale groups → create groups → create routes.
func computeDiff(current currentState, target targetState) [][]string {
	var phases [][]string

	// Build lookup sets for target.
	targetGroupSet := make(map[string]*targetGroup, len(target.groups))
	for i := range target.groups {
		targetGroupSet[target.groups[i].name] = &target.groups[i]
	}

	type routeKey struct {
		group    string
		iface    string
		fallback string
	}
	targetRouteSet := make(map[routeKey]bool, len(target.routes))
	for _, r := range target.routes {
		targetRouteSet[routeKey{group: r.group, iface: r.iface, fallback: r.fallback}] = true
	}

	// Step 1: Delete routes that exist on router but not in target.
	// All route deletes go in one dns-proxy context.
	var routeDeletes []string
	for _, cr := range current.routes {
		key := routeKey{group: cr.group, iface: cr.iface, fallback: cr.fallback}
		if !targetRouteSet[key] {
			routeDeletes = append(routeDeletes, fmt.Sprintf("no route object-group %s %s", cr.group, cr.iface))
		}
	}
	if len(routeDeletes) > 0 {
		phase := []string{"dns-proxy"}
		phase = append(phase, routeDeletes...)
		phase = append(phase, "exit")
		phases = append(phases, phase)
	}

	// Step 2: Delete groups that should not exist or have different contents.
	// Track deleted groups so we know to recreate their routes in step 4.
	deletedGroups := make(map[string]bool)

	var currentGroupNames []string
	for name := range current.groups {
		currentGroupNames = append(currentGroupNames, name)
	}
	sort.Strings(currentGroupNames)

	var groupDeletes []string
	for _, name := range currentGroupNames {
		tg, wantExists := targetGroupSet[name]
		if !wantExists {
			groupDeletes = append(groupDeletes, fmt.Sprintf("no object-group fqdn %s", name))
			deletedGroups[name] = true
			continue
		}
		if !groupDataEqual(current.groups[name], *tg) {
			groupDeletes = append(groupDeletes, fmt.Sprintf("no object-group fqdn %s", name))
			deletedGroups[name] = true
		}
	}
	if len(groupDeletes) > 0 {
		phases = append(phases, groupDeletes)
	}

	// Step 3: Create/recreate groups.
	// Each group is its own context block (enter → includes → excludes → exit).
	for _, tg := range target.groups {
		if data, exists := current.groups[tg.name]; exists && groupDataEqual(data, tg) {
			continue // Already correct on router.
		}

		phase := []string{fmt.Sprintf("object-group fqdn %s", tg.name)}
		for _, domain := range tg.includes {
			phase = append(phase, fmt.Sprintf("include %s", domain))
		}
		for _, subnet := range tg.subnets {
			phase = append(phase, fmt.Sprintf("include %s", subnet))
		}
		for _, domain := range tg.excludes {
			phase = append(phase, fmt.Sprintf("exclude %s", domain))
		}
		phase = append(phase, "exit")
		phases = append(phases, phase)
	}

	// Step 4: Create routes that are new or whose group was recreated.
	// All route creates go in one dns-proxy context.
	currentRouteSet := make(map[routeKey]bool, len(current.routes))
	for _, cr := range current.routes {
		currentRouteSet[routeKey{group: cr.group, iface: cr.iface, fallback: cr.fallback}] = true
	}

	var routeCreates []string
	for _, tr := range target.routes {
		key := routeKey{group: tr.group, iface: tr.iface, fallback: tr.fallback}
		if !currentRouteSet[key] || deletedGroups[tr.group] {
			cmd := fmt.Sprintf("route object-group %s %s auto", tr.group, tr.iface)
			if tr.fallback == "reject" {
				cmd += " reject"
			}
			routeCreates = append(routeCreates, cmd)
		}
	}
	if len(routeCreates) > 0 {
		phase := []string{"dns-proxy"}
		phase = append(phase, routeCreates...)
		phase = append(phase, "exit")
		phases = append(phases, phase)
	}

	return phases
}

// groupDataEqual checks if current router state matches the target group.
func groupDataEqual(current currentGroupData, target targetGroup) bool {
	// On the router, subnets appear as regular entries alongside domains.
	allIncludes := target.includes
	if len(target.subnets) > 0 {
		allIncludes = make([]string, 0, len(target.includes)+len(target.subnets))
		allIncludes = append(allIncludes, target.includes...)
		allIncludes = append(allIncludes, target.subnets...)
	}
	return domainsEqual(current.includes, allIncludes) &&
		domainsEqual(current.excludes, target.excludes)
}

// domainsEqual checks if two domain slices contain the same elements (order-insensitive).
func domainsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]int, len(a))
	for _, d := range a {
		set[d]++
	}
	for _, d := range b {
		set[d]--
		if set[d] < 0 {
			return false
		}
	}
	return true
}

// applyCommands sends command phases to the router via RCI POST.
// Each phase is sent as a single RCI batch to preserve CLI context.
func (s *ServiceImpl) applyCommands(ctx context.Context, phases [][]string) error {
	for i, phase := range phases {
		payload := make([]map[string]string, len(phase))
		for j, cmd := range phase {
			payload[j] = map[string]string{"parse": cmd}
		}

		if _, err := s.ndms.RCIPost(ctx, payload); err != nil {
			return fmt.Errorf("rci phase %d: %w", i, err)
		}
	}
	return nil
}
