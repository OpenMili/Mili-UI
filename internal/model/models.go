package model

type CycleResetPolicy struct {
	Enabled             bool    `json:"enabled"`
	IntervalDays        int     `json:"intervalDays"`
	ResetTrafficOnCycle bool    `json:"resetTrafficOnCycle"`
	MaxCycles           int     `json:"maxCycles"`
	CurrentCycle        int     `json:"currentCycle"`
	NextResetAt         *string `json:"nextResetAt"`
}

type NodeCredentials struct {
	UUID        string `json:"uuid,omitempty"`
	Password    string `json:"password,omitempty"`
	Username    string `json:"username,omitempty"`
	AuthEnabled bool   `json:"authEnabled,omitempty"`
	SNI         string `json:"sni,omitempty"`
	CertID      string `json:"certId,omitempty"`
	PublicKey   string `json:"publicKey,omitempty"`
	PrivateKey  string `json:"privateKey,omitempty"`
	ShortID     string `json:"shortId,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Transport   string `json:"transport,omitempty"`
}

type ProxyNode struct {
	PauseReason      string           `json:"pauseReason,omitempty"`
	ID               string           `json:"id"`
	Tag              string           `json:"tag"`
	Remark           string           `json:"remark"`
	Protocol         string           `json:"protocol"`
	IPStack          string           `json:"ipStack"`
	Listen           string           `json:"listen"`
	Port             int              `json:"port"`
	Enabled          bool             `json:"enabled"`
	ActiveClients    int              `json:"activeClients"`
	UsedUpGB         float64          `json:"usedUpGB"`
	UsedDownGB       float64          `json:"usedDownGB"`
	QuotaPerCycleGB  float64          `json:"quotaPerCycleGB"`
	SpeedLimitMbps   int              `json:"speedLimitMbps"`
	MaxConcurrentIps int              `json:"maxConcurrentIps"`
	CyclePolicy      CycleResetPolicy `json:"cyclePolicy"`
	OutboundTag      string           `json:"outboundTag"`
	RuleIds          []string         `json:"ruleIds"`
	Credentials      NodeCredentials  `json:"credentials"`
	ShareURI         string           `json:"shareUri"`
}

type Subscription struct {
	Group               string           `json:"group,omitempty"`
	ExpiresAt           string           `json:"expiresAt,omitempty"`
	PauseReason         string           `json:"pauseReason,omitempty"`
	ID                  string           `json:"id"`
	Name                string           `json:"name"`
	Token               string           `json:"token"`
	Enabled             bool             `json:"enabled"`
	NodeIds             []string         `json:"nodeIds"`
	UsedUpGB            float64          `json:"usedUpGB"`
	UsedDownGB          float64          `json:"usedDownGB"`
	QuotaPerCycleGB     float64          `json:"quotaPerCycleGB"`
	CyclePolicy         CycleResetPolicy `json:"cyclePolicy"`
	RuleIds             []string         `json:"ruleIds"`
	OverrideOutboundTag *string          `json:"overrideOutboundTag"`
	IncludeIPv6Nodes    bool             `json:"includeIpv6Nodes"`
	CreatedAt           string           `json:"createdAt"`
}

type RoutingRule struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Priority int    `json:"priority"`
	Tier     string `json:"tier"`
	// Older installations interleaved subscription and node defaults with rules.
	AfterDefaults int      `json:"afterDefaults,omitempty"`
	TargetIds     []string `json:"targetIds"`
	MatchType     string   `json:"matchType"`
	MatchValues   []string `json:"matchValues"`
	OutboundTag   string   `json:"outboundTag"`
	OutboundTags  []string `json:"outboundTags,omitempty"`
	HitCount      int64    `json:"hitCount"`
}

type OutboundCredentials struct {
	Username       string   `json:"username,omitempty"`
	Password       string   `json:"password,omitempty"`
	UUID           string   `json:"uuid,omitempty"`
	SNI            string   `json:"sni,omitempty"`
	PrivateKey     string   `json:"privateKey,omitempty"`
	PublicKey      string   `json:"publicKey,omitempty"`
	LocalAddresses []string `json:"localAddresses,omitempty"`
}

type OutboundItem struct {
	ProbedAt         string               `json:"probedAt,omitempty"`
	Members          []string             `json:"members,omitempty"`
	ID               string               `json:"id"`
	Tag              string               `json:"tag"`
	Name             string               `json:"name"`
	Kind             string               `json:"kind"`
	Server           string               `json:"server"`
	Region           string               `json:"region"`
	CountryCode      string               `json:"countryCode"`
	LatencyMs        *float64             `json:"latencyMs"`
	Status           string               `json:"status"`
	DetourTag        string               `json:"detourTag,omitempty"`
	Source           string               `json:"source"`
	MonthlyTrafficGB float64              `json:"monthlyTrafficGB"`
	Credentials      *OutboundCredentials `json:"credentials,omitempty"`
	ProviderOrderID  string               `json:"providerOrderId,omitempty"`
}

type WarpConfig struct {
	ProbedAt      string   `json:"probedAt,omitempty"`
	Enabled       bool     `json:"enabled"`
	Mode          string   `json:"mode"`
	Tier          string   `json:"tier"`
	EndpointStack string   `json:"endpointStack"`
	Endpoint      string   `json:"endpoint"`
	AssignedIPv4  string   `json:"assignedIPv4"`
	AssignedIPv6  string   `json:"assignedIPv6"`
	ExitRegion    string   `json:"exitRegion"`
	LatencyMs     *float64 `json:"latencyMs"`
	LicenseKey    string   `json:"licenseKey"`
	PrivateKey    string   `json:"-"`
	Reserved      []int    `json:"-"`
}

type VpnGateNode struct {
	ID          string  `json:"id"`
	Hostname    string  `json:"hostname"`
	IP          string  `json:"ip"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Protocol    string  `json:"protocol"`
	Port        int     `json:"port"`
	PingMs      float64 `json:"pingMs"`
	SpeedMbps   float64 `json:"speedMbps"`
	UptimeHours int     `json:"uptimeHours"`
	BridgePort  *int    `json:"bridgePort"`
	Active      bool    `json:"active"`
	OvpnConfig  string  `json:"-"`
}

type VpnGatePoolConfig struct {
	Enabled       bool          `json:"enabled"`
	Fetched       bool          `json:"fetched"`
	IsolationMode string        `json:"isolationMode"`
	AutoFailover  bool          `json:"autoFailover"`
	LastSyncedAt  *string       `json:"lastSyncedAt"`
	Nodes         []VpnGateNode `json:"nodes"`
}

type CountryOption struct {
	Label string `json:"label"`
	Code  string `json:"code"`
}

type AuxiliaryFreeNode struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	ProtocolLabel      string          `json:"protocolLabel"`
	Enabled            bool            `json:"enabled"`
	ExitCountry        string          `json:"exitCountry"`
	CountryCode        string          `json:"countryCode"`
	AvailableCountries []CountryOption `json:"availableCountries"`
	LocalSocksAddr     string          `json:"localSocksAddr"`
	LatencyMs          *float64        `json:"latencyMs"`
}

type ResidentialOffer struct {
	SkuID          string   `json:"skuId"`
	ProviderID     string   `json:"providerId"`
	ProviderName   string   `json:"providerName"`
	Country        string   `json:"country"`
	CountryCode    string   `json:"countryCode"`
	City           string   `json:"city"`
	IpType         string   `json:"ipType"`
	BillingModel   string   `json:"billingModel"`
	PriceUSD       float64  `json:"priceUsd"`
	UnitLabel      string   `json:"unitLabel"`
	Protocols      []string `json:"protocols"`
	PurityScore    int      `json:"purityScore"`
	AsnLabel       string   `json:"asnLabel"`
	CommissionRate float64  `json:"commissionRate"`
}

type ProviderOrder struct {
	ID            string           `json:"id"`
	Offer         ResidentialOffer `json:"offer"`
	CheckoutURL   string           `json:"checkoutUrl"`
	BindNodeID    string           `json:"bindNodeId,omitempty"`
	ParentOrderID string           `json:"parentOrderId,omitempty"`
	Status        string           `json:"status"`
	CreatedAt     string           `json:"createdAt"`
	LastEventAt   string           `json:"lastEventAt,omitempty"`
}

func (e PartnerWebhookEvent) IsRefund() bool { return e.Event == "order.refunded" }

type ProvisionedResidentialProxy struct {
	ProviderAllocationID string  `json:"providerAllocationId,omitempty"`
	ID                   string  `json:"id"`
	OrderID              string  `json:"orderId"`
	ProviderName         string  `json:"providerName"`
	Country              string  `json:"country"`
	CountryCode          string  `json:"countryCode"`
	City                 string  `json:"city"`
	IpType               string  `json:"ipType"`
	ExitIP               string  `json:"exitIp"`
	Protocol             string  `json:"protocol"`
	OutboundTag          string  `json:"outboundTag"`
	PurityScore          int     `json:"purityScore"`
	UsedGB               float64 `json:"usedGB"`
	QuotaGB              float64 `json:"quotaGB"`
	ExpiresAt            string  `json:"expiresAt"`
	Status               string  `json:"status"`
}

type PartnerWebhookEvent struct {
	PartnerID      string  `json:"partnerId,omitempty"`
	ID             string  `json:"id"`
	Event          string  `json:"event"`
	ProviderName   string  `json:"providerName"`
	OrderID        string  `json:"orderId"`
	SkuID          string  `json:"skuId"`
	GrossAmountUSD float64 `json:"grossAmountUsd"`
	CommissionRate float64 `json:"commissionRate"`
	CommissionUSD  float64 `json:"commissionUsd"`
	SignatureValid bool    `json:"signatureValid"`
	OccurredAt     string  `json:"occurredAt"`
}

type LiveConnection struct {
	ID             string  `json:"id"`
	SourceIP       string  `json:"sourceIp"`
	SourceGeo      string  `json:"sourceGeo"`
	EntryLabel     string  `json:"entryLabel"`
	NodeID         string  `json:"nodeId,omitempty"`
	SubscriptionID string  `json:"subscriptionId,omitempty"`
	TargetHost     string  `json:"targetHost"`
	Network        string  `json:"network"`
	OutboundTag    string  `json:"outboundTag"`
	RuleMatched    string  `json:"ruleMatched"`
	RateMbps       float64 `json:"rateMbps"`
	TransferredMB  float64 `json:"transferredMB"`
	DurationSec    int     `json:"durationSec"`
}

type CoreLogEntry struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Level   string `json:"level"`
	Module  string `json:"module"`
	Message string `json:"message"`
}

type TelemetryPoint struct {
	Time        string  `json:"time"`
	RxMbps      float64 `json:"rxMbps"`
	TxMbps      float64 `json:"txMbps"`
	Connections int     `json:"connections"`
}

type HostUnlock struct {
	Label string `json:"label"`
	OK    bool   `json:"ok"`
}

type HostStatus struct {
	MeterSince        string       `json:"meterSince,omitempty"`
	QuotaPaused       bool         `json:"quotaPaused"`
	PeriodStart       string       `json:"periodStart,omitempty"`
	Hostname          string       `json:"hostname"`
	PublicIPv4        string       `json:"publicIPv4"`
	PublicIPv6        string       `json:"publicIPv6"`
	IPv6Available     bool         `json:"ipv6Available"`
	IPv6Subnet        string       `json:"ipv6Subnet"`
	OS                string       `json:"os"`
	Kernel            string       `json:"kernel"`
	CoreName          string       `json:"coreName"`
	CoreVersion       string       `json:"coreVersion"`
	UptimeText        string       `json:"uptimeText"`
	CPUPercent        float64      `json:"cpuPercent"`
	MemUsedMB         int64        `json:"memUsedMB"`
	MemTotalMB        int64        `json:"memTotalMB"`
	DiskUsedGB        float64      `json:"diskUsedGB"`
	DiskTotalGB       float64      `json:"diskTotalGB"`
	UsedUpMonthGB     float64      `json:"usedUpMonthGB"`
	UsedDownMonthGB   float64      `json:"usedDownMonthGB"`
	ActiveConnections int          `json:"activeConnections"`
	HostUnlocks       []HostUnlock `json:"hostUnlocks"`
	CoreRunning       bool         `json:"coreRunning"`
	CoreApplyStatus   string       `json:"coreApplyStatus,omitempty"`
	CoreBinaryFound   bool         `json:"coreBinaryFound"`
	InContainer       bool         `json:"inContainer"`
	IPv4IsPrivate     bool         `json:"ipv4IsPrivate"`
	LastReloadedAt    string       `json:"lastReloadedAt"`
}

type ManagedCertificate struct {
	Untrusted     bool     `json:"untrusted,omitempty"`
	RenewalError  string   `json:"renewalError,omitempty"`
	LastAttempt   string   `json:"lastAttempt,omitempty"`
	ID            string   `json:"id"`
	Domain        string   `json:"domain"`
	Method        string   `json:"method"`
	DnsProvider   string   `json:"dnsProvider,omitempty"`
	CA            string   `json:"ca"`
	KeyType       string   `json:"keyType"`
	CertPath      string   `json:"certPath"`
	KeyPath       string   `json:"keyPath"`
	ExpiresAt     string   `json:"expiresAt"`
	DaysRemaining int      `json:"daysRemaining"`
	AutoRenew     bool     `json:"autoRenew"`
	Status        string   `json:"status"`
	UsedBy        []string `json:"usedBy"`
}

type DnsUpstream struct {
	ID       string `json:"id"`
	Tag      string `json:"tag"`
	Address  string `json:"address"`
	Detour   string `json:"detour"`
	Strategy string `json:"strategy"`
	Enabled  bool   `json:"enabled"`
}

type HostMapping struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	IP     string `json:"ip"`
}

type RuleSetItem struct {
	VerifiedAt string `json:"verifiedAt,omitempty"`
	Digest     string `json:"digest,omitempty"`
	LocalPath  string `json:"-"`
	ID         string `json:"id"`
	Tag        string `json:"tag"`
	Format     string `json:"format"`
	URL        string `json:"url"`
	RuleCount  int    `json:"ruleCount"`
	UpdatedAt  string `json:"updatedAt"`
	Enabled    bool   `json:"enabled"`
}

type AdminApiKey struct {
	ExpiresAt  string `json:"expiresAt,omitempty"`
	Disabled   bool   `json:"disabled,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	Scope      string `json:"scope"`
	LastUsedAt string `json:"lastUsedAt"`
	CreatedAt  string `json:"createdAt"`
}

type AuditLogEntry struct {
	ID     string `json:"id"`
	Time   string `json:"time"`
	Actor  string `json:"actor"`
	IP     string `json:"ip"`
	Action string `json:"action"`
	Target string `json:"target"`
	Result string `json:"result"`
}

type TgEvents struct {
	QuotaAlert     bool `json:"quotaAlert"`
	CertExpiry     bool `json:"certExpiry"`
	NodeCycleReset bool `json:"nodeCycleReset"`
	LoginAlert     bool `json:"loginAlert"`
	PartnerWebhook bool `json:"partnerWebhook"`
}

// A preset contains only reusable policy. Never persist an existing account's token or usage here.
type SubscriptionTemplate struct {
	Name         string   `json:"name"`
	Group        string   `json:"group"`
	Days         int      `json:"days"`
	Quota        float64  `json:"quota"`
	NodeIds      []string `json:"nodeIds"`
	CycleDays    int      `json:"cycleDays"`
	MaxCycles    int      `json:"maxCycles"`
	ResetTraffic bool     `json:"resetTraffic"`
}

type PanelSettings struct {
	SubscriptionTemplates []SubscriptionTemplate `json:"subscriptionTemplates,omitempty"`
	BillingMode           string                 `json:"billingMode"`
	MonthlyQuotaGB        float64                `json:"monthlyQuotaGB"`
	BillingResetDay       int                    `json:"billingResetDay"`
	VpsPrice              float64                `json:"vpsPrice"`
	VpsCurrency           string                 `json:"vpsCurrency"`
	VpsBillingCycle       string                 `json:"vpsBillingCycle"`
	VpsExpiresAt          string                 `json:"vpsExpiresAt"`
	AlertThresholdPct     int                    `json:"alertThresholdPct"`
	AutoSuspendOnQuota    bool                   `json:"autoSuspendOnQuota"`
	Timezone              string                 `json:"timezone"`
	Language              string                 `json:"language"`
	PanelCertID           *string                `json:"panelCertId"`
	SubCertID             *string                `json:"subCertId"`
	ForceHTTPS            bool                   `json:"forceHttps"`
	IPv6Enabled           bool                   `json:"ipv6Enabled"`
	DefaultListenMode     string                 `json:"defaultListenMode"`
	DefaultShareAddress   string                 `json:"defaultShareAddress"`
	CustomShareHost       string                 `json:"customShareHost"`
	CustomShareHostV6     string                 `json:"customShareHostV6"`
	ShowMarketplace       bool                   `json:"showMarketplace"`
	IPv6SubnetCidr        string                 `json:"ipv6SubnetCidr"`
	DnsStrategy           string                 `json:"dnsStrategy"`
	BbrMode               string                 `json:"bbrMode"`
	SniffEnabled          bool                   `json:"sniffEnabled"`
	AutoFirewallSync      bool                   `json:"autoFirewallSync"`
	FirewallBackend       string                 `json:"firewallBackend"`
	AdminUsername         string                 `json:"adminUsername"`
	WebPath               string                 `json:"webPath"`
	ListenPort            int                    `json:"listenPort"`
	TwoFactorEnabled      bool                   `json:"twoFactorEnabled"`
	TwoFactorSecret       string                 `json:"twoFactorSecret"`
	Fail2banThreshold     int                    `json:"fail2banThreshold"`
	Fail2banBanMinutes    int                    `json:"fail2banBanMinutes"`
	LoginIpWhitelist      string                 `json:"loginIpWhitelist"`
	CoreVersionPinned     string                 `json:"coreVersionPinned,omitempty"`
	CoreUpdateTarget      string                 `json:"coreUpdateTarget,omitempty"`
	LogLevel              string                 `json:"logLevel"`
	GeoAutoUpdateCron     string                 `json:"geoAutoUpdateCron"`
	TelegramEnabled       bool                   `json:"telegramEnabled"`
	TelegramBotToken      string                 `json:"telegramBotToken"`
	TelegramChatID        string                 `json:"telegramChatId"`
	TgEvents              TgEvents               `json:"tgEvents"`
	WebhookURL            string                 `json:"webhookUrl"`
	AutoBackupEnabled     bool                   `json:"autoBackupEnabled"`
	AutoBackupCron        string                 `json:"autoBackupCron"`
	AutoBackupToTg        bool                   `json:"autoBackupToTg"`
	PrivateMeshEnabled    bool                   `json:"privateMeshEnabled"`
	PrivateMeshToken      string                 `json:"privateMeshToken"`
}

type PanelSnapshot struct {
	HTTPSPort          string                        `json:"httpsPort,omitempty"`
	Host               HostStatus                    `json:"host"`
	Telemetry          []TelemetryPoint              `json:"telemetry"`
	Connections        []LiveConnection              `json:"connections"`
	Logs               []CoreLogEntry                `json:"logs"`
	Nodes              []ProxyNode                   `json:"nodes"`
	Subscriptions      []Subscription                `json:"subscriptions"`
	Warp               WarpConfig                    `json:"warp"`
	VpnGate            VpnGatePoolConfig             `json:"vpngate"`
	AuxFreeNodes       []AuxiliaryFreeNode           `json:"auxFreeNodes"`
	Outbounds          []OutboundItem                `json:"outbounds"`
	Rules              []RoutingRule                 `json:"rules"`
	Offers             []ResidentialOffer            `json:"offers"`
	ProvisionedProxies []ProvisionedResidentialProxy `json:"provisionedProxies"`
	WebhookEvents      []PartnerWebhookEvent         `json:"webhookEvents"`
	ProviderOrders     []ProviderOrder               `json:"providerOrders"`
	Settings           PanelSettings                 `json:"settings"`
	Certificates       []ManagedCertificate          `json:"certificates"`
	DnsUpstreams       []DnsUpstream                 `json:"dnsUpstreams"`
	HostMappings       []HostMapping                 `json:"hostMappings"`
	RuleSets           []RuleSetItem                 `json:"ruleSets"`
	ApiKeys            []AdminApiKey                 `json:"apiKeys"`
	AuditLogs          []AuditLogEntry               `json:"auditLogs"`
}
