package i18n

// TrackerText holds the copy for the requirements, sprint and test tracker
// pages. It is kept apart from Bundle's showcase fields so the tracker copy
// stays in one place.
type TrackerText struct {
	Title           string
	Subtitle        string
	ProjectsHeading string
	NoProjects      string
	NewProject      string
	CreateButton    string
	ColProject      string
	ColRole         string
	ColMembers      string
	ColCreated      string
	YourRole        string
	NoDescription   string
	LocalUser       string

	// Tabs and shared actions.
	TabsLabel           string
	TabOverview         string
	TabRequirements     string
	Archived            string
	ArchivedProjectNote string
	SaveButton          string
	ArchiveButton       string
	RestoreButton       string
	RemoveButton        string

	// Form labels.
	NameLabel        string
	TitleLabel       string
	DescriptionLabel string
	PriorityLabel    string
	EpicLabel        string
	StatusLabel      string
	RoleLabel        string
	CriteriaLabel    string
	CriteriaHint     string

	// Table columns.
	ColCode         string
	ColTitle        string
	ColEpic         string
	ColPriority     string
	ColStatus       string
	ColRequirements string

	// Members and settings.
	MembersHeading     string
	AddMember          string
	AddMemberButton    string
	MemberLabel        string
	MemberHint         string
	SettingsHeading    string
	ArchiveProjectHint string

	// Epics.
	EpicsHeading         string
	NoEpics              string
	NewEpic              string
	CreateEpicButton     string
	EditEpic             string
	NoRequirementsInEpic string
	OpenRequirements     string

	// Requirements.
	RequirementsHeading     string
	NoRequirements          string
	NewRequirement          string
	CreateRequirementButton string
	EditRequirement         string
	NeedEpicFirst           string
	NoCriteria              string
	UpdatedLabel            string
	SearchLabel             string
	AnyOption               string
	ShowArchived            string
	FilterButton            string
	ClearFilter             string
	NoMatches               string

	RoleNames     map[string]string
	PriorityNames map[string]string
	StatusNames   map[string]string

	// Errors.
	ErrRequired    string
	ErrTooLong     string
	ErrInvalid     string
	ErrUnknownUser string
	ErrLastManager string
	ErrNotFound    string
	ErrForbidden   string
	ErrArchived    string
	ErrService     string

	// Storage note on /app.
	StoreLabel      string
	StorePostgres   string
	StoreMemory     string
	StoreMemoryNote string
}

// RoleName returns the localized name of a role code ("pm", "analyst", "qa"),
// falling back to the code itself.
func (t TrackerText) RoleName(code string) string {
	return lookup(t.RoleNames, code)
}

// PriorityName returns the localized name of a priority code, falling back to
// the code itself.
func (t TrackerText) PriorityName(code string) string {
	return lookup(t.PriorityNames, code)
}

// StatusName returns the localized name of a requirement status code,
// falling back to the code itself.
func (t TrackerText) StatusName(code string) string {
	return lookup(t.StatusNames, code)
}

func lookup(names map[string]string, code string) string {
	if name, ok := names[code]; ok {
		return name
	}
	return code
}

func turkishTracker() TrackerText {
	return TrackerText{
		Title:           "Gereksinim, Sprint ve Test Takibi",
		Subtitle:        "Projeleri, gereksinimleri, test senaryolarını ve sprintleri tek yerden izleyin.",
		ProjectsHeading: "Projelerim",
		NoProjects:      "Henüz bir projeniz yok. İlk projeyi oluşturun; yönetici rolü size atanır.",
		NewProject:      "Yeni proje",
		CreateButton:    "Projeyi oluştur",
		ColProject:      "Proje",
		ColRole:         "Rolünüz",
		ColMembers:      "Üye",
		ColCreated:      "Oluşturulma",
		YourRole:        "Rolünüz",
		NoDescription:   "Açıklama eklenmedi.",
		LocalUser:       "Yerel kullanıcı (giriş kapalı)",

		TabsLabel:           "Proje bölümleri",
		TabOverview:         "Genel bakış",
		TabRequirements:     "Gereksinimler",
		Archived:            "Arşivde",
		ArchivedProjectNote: "Bu proje arşivlendi; yönetici geri alana kadar salt okunurdur.",
		SaveButton:          "Kaydet",
		ArchiveButton:       "Arşivle",
		RestoreButton:       "Arşivden çıkar",
		RemoveButton:        "Çıkar",

		NameLabel:        "Proje adı",
		TitleLabel:       "Başlık",
		DescriptionLabel: "Açıklama",
		PriorityLabel:    "Öncelik",
		EpicLabel:        "Epic",
		StatusLabel:      "Durum",
		RoleLabel:        "Rol",
		CriteriaLabel:    "Kabul kriterleri",
		CriteriaHint:     "Her kriteri ayrı satıra yazın; testler bunlara göre yazılır.",

		ColCode:         "Kod",
		ColTitle:        "Başlık",
		ColEpic:         "Epic",
		ColPriority:     "Öncelik",
		ColStatus:       "Durum",
		ColRequirements: "Gereksinim",

		MembersHeading:     "Üyeler",
		AddMember:          "Üye ekle",
		AddMemberButton:    "Ekle",
		MemberLabel:        "E-posta veya kullanıcı anahtarı",
		MemberHint:         "Kişinin daha önce bir kez giriş yapmış olması gerekir.",
		SettingsHeading:    "Proje ayarları",
		ArchiveProjectHint: "Arşivlenen proje silinmez; salt okunur olur ve geri alınabilir.",

		EpicsHeading:         "Epic'ler",
		NoEpics:              "Henüz epic yok. Yönetici ana gereksinimleri epic olarak girer.",
		NewEpic:              "Yeni epic",
		CreateEpicButton:     "Epic oluştur",
		EditEpic:             "Epic'i düzenle",
		NoRequirementsInEpic: "Bu epic altında henüz gereksinim yok.",
		OpenRequirements:     "Gereksinim listesinde aç",

		RequirementsHeading:     "Gereksinimler",
		NoRequirements:          "Henüz gereksinim yok.",
		NewRequirement:          "Yeni gereksinim",
		CreateRequirementButton: "Gereksinim oluştur",
		EditRequirement:         "Gereksinimi düzenle",
		NeedEpicFirst:           "Gereksinim yazmadan önce yöneticinin bir epic oluşturması gerekir.",
		NoCriteria:              "Kabul kriteri eklenmedi.",
		UpdatedLabel:            "Son güncelleme",
		SearchLabel:             "Ara",
		AnyOption:               "Tümü",
		ShowArchived:            "Arşivdekileri göster",
		FilterButton:            "Filtrele",
		ClearFilter:             "Filtreyi temizle",
		NoMatches:               "Filtreye uyan gereksinim yok.",

		RoleNames: map[string]string{
			"pm":      "Proje Yöneticisi",
			"analyst": "İş Analisti",
			"qa":      "QA Analisti",
		},
		PriorityNames: map[string]string{
			"critical": "Kritik",
			"high":     "Yüksek",
			"medium":   "Orta",
			"low":      "Düşük",
		},
		StatusNames: map[string]string{
			"waiting":  "Testleri bekliyor",
			"verified": "Doğrulandı",
			"failed":   "Başarısız",
		},

		ErrRequired:    "Bu alan zorunludur.",
		ErrTooLong:     "Bu alan çok uzun.",
		ErrInvalid:     "Geçerli bir seçim yapın.",
		ErrUnknownUser: "Bu kullanıcı bulunamadı. Önce bir kez giriş yapmalı.",
		ErrLastManager: "Projenin son yöneticisi çıkarılamaz veya rolü değiştirilemez.",
		ErrNotFound:    "Kayıt bulunamadı veya erişiminiz yok.",
		ErrForbidden:   "Rolünüz bu işleme izin vermiyor.",
		ErrArchived:    "Kayıt arşivde; değiştirmeden önce arşivden çıkarın.",
		ErrService:     "Takip verilerine şu anda ulaşılamıyor. Lütfen biraz sonra tekrar deneyin.",

		StoreLabel:      "Takip verileri",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "Bellek içi",
		StoreMemoryNote: "DATABASE_URL tanımlı değil: veriler yeniden başlatmada silinir.",
	}
}

func englishTracker() TrackerText {
	return TrackerText{
		Title:           "Requirements, Sprint and Test Tracker",
		Subtitle:        "Track projects, requirements, test cases and sprints in one place.",
		ProjectsHeading: "My projects",
		NoProjects:      "You have no projects yet. Create the first one; you become its manager.",
		NewProject:      "New project",
		CreateButton:    "Create project",
		ColProject:      "Project",
		ColRole:         "Your role",
		ColMembers:      "Members",
		ColCreated:      "Created",
		YourRole:        "Your role",
		NoDescription:   "No description yet.",
		LocalUser:       "Local user (login off)",

		TabsLabel:           "Project sections",
		TabOverview:         "Overview",
		TabRequirements:     "Requirements",
		Archived:            "Archived",
		ArchivedProjectNote: "This project is archived and read-only until a manager restores it.",
		SaveButton:          "Save",
		ArchiveButton:       "Archive",
		RestoreButton:       "Restore",
		RemoveButton:        "Remove",

		NameLabel:        "Project name",
		TitleLabel:       "Title",
		DescriptionLabel: "Description",
		PriorityLabel:    "Priority",
		EpicLabel:        "Epic",
		StatusLabel:      "Status",
		RoleLabel:        "Role",
		CriteriaLabel:    "Acceptance criteria",
		CriteriaHint:     "One criterion per line; tests are written against them.",

		ColCode:         "Code",
		ColTitle:        "Title",
		ColEpic:         "Epic",
		ColPriority:     "Priority",
		ColStatus:       "Status",
		ColRequirements: "Requirements",

		MembersHeading:     "Members",
		AddMember:          "Add member",
		AddMemberButton:    "Add",
		MemberLabel:        "Email or user key",
		MemberHint:         "The person must have signed in once before.",
		SettingsHeading:    "Project settings",
		ArchiveProjectHint: "Archiving does not delete anything; the project becomes read-only and can be restored.",

		EpicsHeading:         "Epics",
		NoEpics:              "No epics yet. The manager enters the main requirements as epics.",
		NewEpic:              "New epic",
		CreateEpicButton:     "Create epic",
		EditEpic:             "Edit epic",
		NoRequirementsInEpic: "No requirements under this epic yet.",
		OpenRequirements:     "Open in the requirement list",

		RequirementsHeading:     "Requirements",
		NoRequirements:          "No requirements yet.",
		NewRequirement:          "New requirement",
		CreateRequirementButton: "Create requirement",
		EditRequirement:         "Edit requirement",
		NeedEpicFirst:           "The manager must create an epic before requirements can be written.",
		NoCriteria:              "No acceptance criteria yet.",
		UpdatedLabel:            "Last updated",
		SearchLabel:             "Search",
		AnyOption:               "Any",
		ShowArchived:            "Show archived",
		FilterButton:            "Filter",
		ClearFilter:             "Clear filter",
		NoMatches:               "No requirements match the filter.",

		RoleNames: map[string]string{
			"pm":      "Project Manager",
			"analyst": "Business Analyst",
			"qa":      "QA Analyst",
		},
		PriorityNames: map[string]string{
			"critical": "Critical",
			"high":     "High",
			"medium":   "Medium",
			"low":      "Low",
		},
		StatusNames: map[string]string{
			"waiting":  "Waiting for tests",
			"verified": "Verified",
			"failed":   "Failed",
		},

		ErrRequired:    "This field is required.",
		ErrTooLong:     "This field is too long.",
		ErrInvalid:     "Choose a valid option.",
		ErrUnknownUser: "No such user. They must sign in once first.",
		ErrLastManager: "The project's last manager cannot be removed or demoted.",
		ErrNotFound:    "Not found, or you do not have access.",
		ErrForbidden:   "Your role does not allow this action.",
		ErrArchived:    "This record is archived; restore it before changing it.",
		ErrService:     "Tracker data is unavailable right now. Please try again shortly.",

		StoreLabel:      "Tracker data",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "In memory",
		StoreMemoryNote: "DATABASE_URL is not set: data is lost on restart.",
	}
}
