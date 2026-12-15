package session

import "time"

type Session struct {
	EquipSwitch          EquipSwitch
	PetAutoFeed          bool
	HomunAutoFeed        bool
	TuroranFeatures      uint32
	PersonalExp          int32
	PersonalDeath        int32
	PersonalDrop         int32
	AccountID            uint32
	CharID               uint32
	AuthCode             uint32
	UserLevel            uint32
	Sex                  byte
	AdminList            []uint32
	Playing              bool
	Dead                 bool
	KeepLoginID          bool
	SavedUsername        string
	RememberPassword     bool
	NoShift              bool
	OpinionatedUI        bool
	NoCtrl               bool
	BattleMode           bool
	ScriptPath           string // Runtime override; empty uses the configured script.
	LessEffects          bool
	NoEffects            bool
	FogEnabled           bool
	LightDebug           bool
	SimpleAura           bool
	HomunculusCustomAI   bool
	HomunculusAggressive bool
	MercenaryCustomAI    bool
	MercenaryAggressive  bool
	ShowEquip            bool
	GuildID              uint32
	EmblemVersion        uint32
	GuildName            string
	GuildTitle           string
	Guild                Guild
	PendingGuildName     string
	SnapTargets          bool
	SnapItems            bool
	AttackRange          int // Server-reported range; zero until received.
	CharServers          []CharServer
	CharServerIndex      int
	Characters           []Character
	Selected             Character
	Zone                 ZoneServer
	ServerTick           uint32
	ServerTickAt         time.Time
	PlayerX              int
	PlayerY              int
	PlayerDir            int
	Vitals               Vitals
	Progress             Progress
	Inventory            Inventory
	Storage              Storage
	GuildStorage         Storage
	Cart                 Cart
	Stats                Stats
	Skills               Skills
	Spirits              Spirits
	Hotkeys              Hotkeys
	Quests               Quests
	Instance             Instance
	Statuses             Statuses
	Friends              Friends
	Whisper              WhisperSettings
	SuperNovicePrayer    SuperNovicePrayer
	Party                Party
	Movement             Movement
	Homunculus           Companion
	Mercenary            Companion
	Warpra               WarpraCatalog
}

func New() *Session {
	return &Session{FogEnabled: true, Whisper: DefaultWhisperSettings()}
}

func (s *Session) SelectCharacter(character Character) {
	if s == nil {
		return
	}
	s.CharID = character.ID
	s.Selected = character
	s.AttackRange = 0
	s.Dead = false
	s.ShowEquip = false
	s.GuildID = 0
	s.EmblemVersion = 0
	s.GuildName = ""
	s.GuildTitle = ""
	s.Guild = Guild{}
	s.PendingGuildName = ""
	s.Zone = ZoneServer{}
	s.ServerTick = 0
	s.ServerTickAt = time.Time{}
	s.PlayerX = 0
	s.PlayerY = 0
	s.PlayerDir = 0
	s.Vitals = VitalsFromCharacter(character)
	s.Progress = ProgressFromCharacter(character)
	s.Inventory = Inventory{Zeny: character.Money}
	s.Storage = Storage{}
	s.GuildStorage = Storage{}
	s.Cart = Cart{}
	s.Stats = StatsFromCharacter(character)
	s.Skills = Skills{}
	s.Spirits = Spirits{}
	s.Hotkeys = Hotkeys{}
	s.Quests = Quests{}
	s.Instance = Instance{}
	s.Statuses = Statuses{}
	s.Friends = Friends{}
	s.SuperNovicePrayer = SuperNovicePrayer{}
	s.Party = Party{}
	s.Movement = Movement{}
	s.Homunculus = Companion{}
	s.Mercenary = Companion{}
	s.Warpra = WarpraCatalog{}
}

func (s *Session) SelectedCharacter() Character {
	if s == nil {
		return Character{Name: "Player"}
	}
	if s.Selected.ID != 0 {
		return s.Selected
	}
	for _, character := range s.Characters {
		if character.ID == s.CharID {
			return character
		}
	}
	if len(s.Characters) > 0 {
		return s.Characters[0]
	}
	return Character{ID: s.CharID, Name: "Player", Job: 0}
}

func (s *Session) IsAdminID(id uint32) bool {
	if s == nil || id == 0 {
		return false
	}
	for _, adminID := range s.AdminList {
		if adminID == id {
			return true
		}
	}
	return false
}

func VitalsFromCharacter(character Character) Vitals {
	return Vitals{
		HP:    int(character.HP),
		MaxHP: int(character.MaxHP),
		SP:    int(character.SP),
		MaxSP: int(character.MaxSP),
	}
}

func ProgressFromCharacter(character Character) Progress {
	return Progress{
		BaseLevel: int(character.Level),
		JobLevel:  int(character.JobLevel),
	}
}

func StatsFromCharacter(character Character) Stats {
	return Stats{
		Str: int(character.Str),
		Agi: int(character.Agi),
		Vit: int(character.Vit),
		Int: int(character.Int),
		Dex: int(character.Dex),
		Luk: int(character.Luk),
	}
}

func (s *Session) SyncServerTick(tick uint32, at time.Time) {
	if s == nil {
		return
	}
	s.ServerTick = tick
	s.ServerTickAt = at
}

func (s *Session) EstimatedServerTick(at time.Time) (uint32, bool) {
	if s == nil || s.ServerTickAt.IsZero() {
		return 0, false
	}
	elapsed := at.Sub(s.ServerTickAt)
	if elapsed < 0 {
		elapsed = 0
	}
	return s.ServerTick + uint32(elapsed/time.Millisecond), true
}

// ElapsedSinceServerTick is how long ago, by the estimated server clock, the
// server tick start was. The estimate is calibrated once per map load and lags
// the server by the one-way latency, so on a fast link a tick stamped a moment
// ago can read slightly ahead of it. That is zero elapsed, never a negative
// number: the unsigned difference used to wrap to about 49.7 days, which made
// every walk that landed in that window draw as already finished.
func (s *Session) ElapsedSinceServerTick(start uint32, at time.Time) (time.Duration, bool) {
	current, ok := s.EstimatedServerTick(at)
	if !ok {
		return 0, false
	}
	// A signed difference also survives the 2^32 ms (about 49.7 days) tick wrap.
	elapsedMS := int32(current - start)
	if elapsedMS < 0 {
		elapsedMS = 0
	}
	return time.Duration(elapsedMS) * time.Millisecond, true
}

type CharServer struct {
	Address   string
	Port      uint16
	Name      string
	UserCount uint16
	State     uint16
	Property  uint16
}

type Character struct {
	ID        uint32
	Exp       int64
	Money     int64
	Name      string
	Slot      uint8
	Level     int16
	JobLevel  int16
	Job       int16
	HP        int
	MaxHP     int
	SP        int
	MaxSP     int
	Str       uint8
	Agi       uint8
	Vit       uint8
	Int       uint8
	Dex       uint8
	Luk       uint8
	Hair      int16
	HairColor uint8
	HeadPal   int16
	BodyPal   int16
	Weapon    int16
	Shield    int16
	HeadTop   int16
	HeadMid   int16
	HeadLow   int16
	Option    uint32
}

type Guild struct {
	ID               uint32
	IsMaster         bool
	Right            uint32
	MenuAccess       uint32
	Level            uint32
	UserNum          uint32
	MaxUserNum       uint32
	UserAverageLevel uint32
	Exp              uint32
	MaxExp           uint32
	Point            uint32
	Honor            uint32
	Virtue           uint32
	EmblemVersion    uint32
	Name             string
	MasterName       string
	ManageLand       string
	Zeny             uint32
	Members          []GuildMember
	Positions        []GuildPosition
	SkillPoints      int
	Skills           []Skill
	ExpelHistory     []GuildExpelHistory
	NoticeSubject    string
	Notice           string
	Relations        []GuildRelation
	Castles          []GuildCastle
}

const (
	GuildRelationAlliance   uint32 = 0
	GuildRelationOpposition uint32 = 1
)

type GuildRelation struct {
	Relation uint32
	GuildID  uint32
	Name     string
}

// GuildCastle is one owned agit/castle from ZC_GUILD_AGIT_INFO (0x0B27),
// with optional economy/defense from ZC_REQ_ACK_AGIT_INVESTMENT (0x0B2D).
type GuildCastle struct {
	ID            uint8
	Economy       int32
	Defense       int32
	HasInvestment bool
}

type GuildMember struct {
	AccountID    uint32
	CharID       uint32
	HeadType     uint16
	HeadPalette  uint16
	Sex          uint16
	Job          uint16
	Level        uint16
	MemberExp    uint32
	CurrentState uint32
	PositionID   uint32
	LastLogin    uint32
	Memo         string
	CharName     string
}

func (m GuildMember) Online() bool {
	return m.CurrentState != 0
}

type GuildPosition struct {
	PositionID     uint32
	Right          uint32
	HasPermissions bool
	Ranking        uint32
	PayRate        uint32
	PosName        string
}

func (s *Session) GuildRights() uint32 {
	if s == nil {
		return 0
	}
	for _, member := range s.Guild.Members {
		if member.AccountID != s.AccountID || member.CharID != s.CharID {
			continue
		}
		for _, position := range s.Guild.Positions {
			if position.PositionID == member.PositionID && position.HasPermissions {
				return position.Right
			}
		}
		break
	}
	return s.Guild.Right
}

type GuildExpelHistory struct {
	CharID   uint32
	CharName string
	Account  string
	Reason   string
}

type Vitals struct {
	HP    int
	MaxHP int
	SP    int
	MaxSP int
	AP    int
	MaxAP int
}

type Progress struct {
	BaseLevel   int
	JobLevel    int
	BaseExp     int64
	NextBaseExp int64
	JobExp      int64
	NextJobExp  int64
}

type Inventory struct {
	Zeny      int64
	Weight    int
	MaxWeight int
	Items     []InventoryItem
}

type Storage struct {
	Open            bool
	PasswordPending bool
	Amount          int
	MaxAmount       int
	Items           []InventoryItem
}

type Cart struct {
	Open      bool
	Amount    int
	MaxAmount int
	Weight    int
	MaxWeight int
	Items     []InventoryItem
}

type InventoryItem struct {
	Index          uint16
	ItemID         uint32
	Type           uint8
	Location       uint32 // Allowed equipment slots.
	WearLocation   uint32 // Occupied equipment slots, or zero when unequipped.
	Identified     bool
	Amount         int
	Equip          bool
	Equipped       bool
	Favorite       bool
	Damaged        bool
	Refine         uint8
	Grade          uint8
	Cards          [4]uint32
	Options        [5]ItemOption
	ForgeOptions   [3]ItemOption
	SwitchLocation uint32
}

// ItemOption is one renewal random option or forge option.
type ItemOption struct {
	Index int16
	Value int16
	Param uint8
}

type Stats struct {
	Points int
	Str    int
	Agi    int
	Vit    int
	Int    int
	Dex    int
	Luk    int

	StrBonus int
	AgiBonus int
	VitBonus int
	IntBonus int
	DexBonus int
	LukBonus int

	StrCost int
	AgiCost int
	VitCost int
	IntCost int
	DexCost int
	LukCost int

	TraitPoints                                                int
	Pow, Sta, Wis, Spl, Con, Crt                               int
	PowBonus, StaBonus, WisBonus, SplBonus, ConBonus, CrtBonus int
	PowCost, StaCost, WisCost, SplCost, ConCost, CrtCost       int

	Attack        int
	AttackBonus   int
	MatkMin       int
	MatkMax       int
	Defense       int
	DefenseBonus  int
	MDefense      int
	MDefenseBonus int
	Hit           int
	Flee          int
	FleeBonus     int
	Critical      int
	ASPD          int
	ASPDBonus     int
	PAtk          int
	SMatk         int
	Res           int
	MRes          int
	HPlus         int
	CRate         int
}

type Skills struct {
	Points    int
	List      []Skill
	Cooldowns map[uint16]SkillCooldown
}

type Skill struct {
	ID         uint16
	Type       uint32
	Level      int
	MaxLevel   int
	SPCost     int
	Range      int
	Name       string
	Upgradable bool
}

type Companion struct {
	ID           uint32
	Active       bool
	Name         string
	Flags        uint8
	Level        int
	Hunger       int
	Intimacy     int
	ItemID       uint32
	Faith        int
	SummonCount  int
	Calls        uint32
	Kills        uint32
	ExpireTick   uint32
	Attack       int
	MagicAttack  int
	Hit          int
	Critical     int
	Defense      int
	MagicDefense int
	Flee         int
	ASPD         int
	HP           int
	MaxHP        int
	SP           int
	MaxSP        int
	Exp          uint64
	MaxExp       uint64
	AttackRange  int
	Job          int16
	Skills       Skills
}

type HotkeySlot struct {
	Type  uint8
	ID    uint32
	Level uint16
}

type Hotkeys struct {
	Loaded  bool
	Version int
	Slots   []HotkeySlot
	Extra   map[uint16][]HotkeySlot
}

type Movement struct {
	ServerSpeed    int
	HasServerSpeed bool
}

type Statuses struct {
	Active map[uint16]StatusEffect
}

type Friends struct {
	List []Friend
}

type WhisperSettings struct {
	OpenStrangers bool
	OpenFriends   bool
	Alert         bool
	Configured    bool
}

func DefaultWhisperSettings() WhisperSettings {
	return WhisperSettings{
		OpenStrangers: true,
		OpenFriends:   true,
		Alert:         true,
		Configured:    true,
	}
}

type Friend struct {
	AccountID uint32
	CharID    uint32
	Name      string
	State     uint8
}

func (f Friend) Online() bool {
	return f.State == 0
}

type Party struct {
	Name          string
	Members       []PartyMember
	ExpShare      uint32
	ItemPickup    uint8
	ItemDivision  uint8
	RefuseInvites bool
}

func (p Party) Active() bool {
	return p.Name != "" || len(p.Members) > 0
}

type PartyMember struct {
	AccountID uint32
	CharID    uint32
	Name      string
	MapName   string
	Role      uint32
	State     uint8
	X         int
	Y         int
	HP        int
	MaxHP     int
	Job       int16
	Level     int16
	Dead      bool
}

func (m PartyMember) Online() bool {
	return m.State == 0
}

func (m PartyMember) Leader() bool {
	return m.Role == 0
}

type StatusEffect struct {
	ID          uint16
	Source      uint32
	StartedAt   time.Time
	ExpiresAt   time.Time
	HasDuration bool
}

type ZoneServer struct {
	Address string
	Port    uint16
	MapName string
}
