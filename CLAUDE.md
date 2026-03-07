## Важные правила работы

- **НЕ МЕНЯТЬ КОД** без явного запроса пользователя
- Исследовать проблему → показать результат → ждать указаний
- Предлагать решения, но НЕ реализовывать их автоматически
- Если пользователь спрашивает "почему X?" — это вопрос, а не просьба исправить
- **При добавлении нового функционала — строго придерживаться текущей архитектуры** (и backend, и frontend)
- **Сначала понять бизнес-логику**, потом вносить правки. Не писать код, пока не разобрался, как работает существующая система

---

## Frontend Architecture (v1.9.0)

### Стек

- **SvelteKit** + **Svelte 5** (runes: `$props`, `$state`, `$derived`, `$effect`, `$bindable`)
- **TypeScript** — строгая типизация, интерфейсы для props
- **Skeleton UI** + custom CSS variables
- **superforms** + **zod** — формы с валидацией

### Структура `frontend/src/`

```
frontend/src/
├── lib/
│   ├── api/
│   │   └── client.ts         # API клиент (все HTTP запросы)
│   ├── components/
│   │   ├── ui/               # Переиспользуемые UI-примитивы
│   │   │   ├── Button.svelte
│   │   │   ├── Card.svelte
│   │   │   ├── Modal.svelte
│   │   │   ├── FormField.svelte
│   │   │   ├── Toggle.svelte      # Controlled toggle (checked + onchange)
│   │   │   ├── StatusBadge.svelte  # Статус-бейдж (running/stopped/dead/paused)
│   │   │   └── index.ts
│   │   ├── layout/           # Каркас страниц
│   │   │   ├── PageContainer.svelte
│   │   │   ├── PageHeader.svelte
│   │   │   ├── LoadingSpinner.svelte
│   │   │   ├── EmptyState.svelte
│   │   │   └── index.ts
│   │   ├── tunnels/          # Компоненты туннелей
│   │   │   ├── TunnelCard.svelte         # Тонкий оркестратор (61 строка)
│   │   │   ├── TunnelCardHeader.svelte   # Заголовок + статус + connectivity
│   │   │   ├── TunnelCardDetails.svelte  # Сервер, трафик, primary toggle
│   │   │   ├── TunnelCardActions.svelte  # Кнопки start/stop/restart/delete
│   │   │   ├── TunnelEditHeader.svelte   # Sticky-хедер страницы редактирования
│   │   │   ├── ImportTunnelForm.svelte   # Drag-and-drop импорт конфига
│   │   │   ├── AWGAdvancedParams.svelte  # Расширенные параметры AWG
│   │   │   ├── ExternalTunnelCard.svelte
│   │   │   ├── AdoptTunnelDialog.svelte
│   │   │   └── index.ts
│   │   ├── pingcheck/        # Компоненты мониторинга
│   │   │   ├── PingCheckStatusCard.svelte   # Карточка статуса туннеля
│   │   │   ├── PingCheckLogsTable.svelte    # Таблица логов проверок
│   │   │   ├── TunnelSettingsModal.svelte   # Модал настроек мониторинга
│   │   │   └── index.ts
│   │   └── settings/         # Компоненты настроек
│   │       ├── PingCheckSettings.svelte     # Секция мониторинга
│   │       ├── SystemInfoSection.svelte     # Системная информация
│   │       ├── LoggingSettings.svelte       # Настройки логирования
│   │       └── index.ts
│   ├── stores/               # Svelte stores
│   │   └── notifications.ts
│   ├── types/                # TypeScript типы
│   │   └── index.ts
│   └── utils/                # Утилиты
│       ├── format.ts         # formatBytes, formatDate, formatTime, formatRelativeTime
│       └── protocols.ts      # Протоколы и сигнатурные пакеты AWG
├── routes/                   # SvelteKit страницы
│   ├── +layout.svelte
│   ├── +page.svelte          # Главная (список туннелей)
│   ├── tunnels/
│   │   ├── [id]/+page.svelte # Редактирование туннеля
│   │   └── new/+page.svelte  # Создание туннеля
│   ├── settings/+page.svelte
│   ├── pingcheck/+page.svelte
│   └── logs/+page.svelte
└── app.html
```

### Паттерны frontend

1. **Компонентная декомпозиция** — страницы-оркестраторы + мелкие компоненты с чёткой ответственностью
2. **Barrel exports** — каждая папка компонентов имеет `index.ts` для чистых импортов
3. **Controlled components** — Toggle использует `{checked}` + `onchange` callback (не `bind:checked`)
4. **Props через интерфейсы** — каждый компонент объявляет `interface Props` с TypeScript типами
5. **Состояние владельца** — API-вызовы и loading-state живут в странице, UI-state — в компоненте
6. **CSS переезжает с компонентом** — при извлечении компонента его стили идут вместе с ним
7. **Shared utils** — общие функции форматирования в `lib/utils/`, не дублировать в компонентах

### Правила при добавлении нового frontend-кода

- Новые UI-примитивы → `lib/components/ui/` + экспорт в `index.ts`
- Новые компоненты фичи → соответствующая папка (`tunnels/`, `pingcheck/`, `settings/`) + экспорт в `index.ts`
- Страница НЕ должна превышать ~300-400 строк. Если больше — выделить компоненты
- Использовать существующие shared-компоненты (Toggle, StatusBadge, Modal, FormField) вместо дублирования
- Svelte 5 runes ONLY: `$props()`, `$state()`, `$derived`, `$effect()`, `$bindable()` — НЕ использовать legacy API

---

## Backend Architecture (v2)

### Структура `internal/`

```
internal/
├── api/              # HTTP handlers (используют интерфейсы)
│   ├── tunnels.go    # TunnelService interface
│   ├── control.go    # Start/Stop/Restart
│   ├── external.go   # ExternalTunnelService interface
│   └── ...
├── server/           # HTTP server, DI, routing
├── tunnel/           # Ядро туннельной логики
│   ├── service/      # Бизнес-логика (Service interface)
│   │   ├── service.go            # Interface definition
│   │   ├── impl.go               # ServiceImpl: struct, New, CRUD, helpers
│   │   ├── service_lifecycle.go  # Start, Stop, Restart, Delete, Reconcile, GetState
│   │   └── service_events.go    # WAN handlers, PingCheck integration, reconcile loop
│   ├── state/        # Single Source of Truth для состояния
│   │   ├── manager.go    # Manager interface
│   │   └── impl.go       # ManagerImpl
│   ├── ops/          # OS-specific операторы
│   │   ├── operator.go              # Operator interface
│   │   ├── operator_os4.go          # Keenetic OS 4.x
│   │   ├── operator_os5.go          # Keenetic OS 5.x (NDMS): core ops
│   │   ├── operator_os5_routing.go  # Endpoint route setup/cleanup/tracking
│   │   └── factory.go               # NewOperator()
│   ├── backend/      # Управление процессами awg
│   │   ├── backend.go    # Backend interface
│   │   ├── userspace.go  # amneziawg-go
│   │   └── kernel.go     # kernel module
│   ├── ndms/         # NDMS client (OS 5.x)
│   │   ├── client.go     # Client interface
│   │   └── impl.go       # ClientImpl
│   ├── wg/           # WireGuard client (awg CLI)
│   │   ├── client.go     # Client interface
│   │   └── impl.go       # ClientImpl
│   ├── firewall/     # iptables management
│   ├── config/       # .conf parsing/generation
│   ├── external/     # External tunnel adoption
│   ├── sysinfo/      # System interface detection
│   ├── types.go      # State, StateInfo, Config, Names, WANEventResult
│   └── errors.go     # ErrNotFound, ErrAlreadyExists, etc.
├── storage/          # JSON file storage
├── pingcheck/        # Tunnel health monitoring (service.go + monitor.go)
├── logging/          # Application logging
├── auth/             # Keenetic authentication
├── testing/          # Speed/connectivity tests
└── sys/              # Low-level system utilities
    ├── exec/         # Command execution
    ├── osdetect/     # OS version detection
    ├── proc/         # Process management
    └── lock/         # File locking
```

### Ключевые интерфейсы

**tunnel/service.Service** — главный интерфейс для API:
- CRUD: `Create`, `Get`, `List`, `Update`, `Delete`
- Lifecycle: `Start`, `Stop`, `Restart`
- Settings: `SetEnabled`, `SetDefaultRoute`
- Import: `Import`
- WAN: `HandleWANUp`, `HandleWANDown`
- State: `GetState`

**tunnel/state.Manager** — единственный источник правды о состоянии:
- `GetState(ctx, tunnelID) StateInfo`

**tunnel/ops.Operator** — OS-specific операции:
- `Create`, `Delete`, `Start`, `Stop`
- `SetupEndpointRoute`, `CleanupEndpointRoute`

### Dependency Injection Flow

```
main.go
  └─> ndms.New(), wg.New(), backend.NewAuto()
        └─> state.New(ndms, wg, backend)
        └─> ops.NewOperatorWithClients(log)
              └─> service.New(store, state, operator, log)
                    └─> server.New(..., tunnelService, externalService, ...)
```

### Паттерны

1. **Interface-based DI** — все зависимости через интерфейсы
2. **Single Source of Truth** — state.Manager для состояния туннелей
3. **OS Abstraction** — ops.Operator скрывает различия OS4/OS5
4. **Backend Abstraction** — kernel vs userspace awg
