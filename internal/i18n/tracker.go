package i18n

// TrackerText holds the copy for the requirements, sprint and test tracker
// pages. It is kept apart from Bundle's shared page text so the tracker copy
// stays in one place.
type TrackerText struct {
	Title           string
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
	TabTests            string
	TabSprints          string
	TabBoard            string
	TabMembers          string
	TabSettings         string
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
	NoRequirementsYet    string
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

	// Requirement detail.
	LinkedTestsHeading string
	NoLinkedTests      string
	InSprintsHeading   string
	NotInSprint        string
	ColTests           string

	// Test cases.
	TestsHeading         string
	NoTests              string
	NoTestMatches        string
	NewTest              string
	CreateTestButton     string
	EditTest             string
	TestDescriptionLabel string
	TestDescriptionHint  string
	LinkedRequirements   string
	NoLinkedRequirements string
	NoRequirementChoices string
	ColSteps             string
	StepsHeading         string
	NoSteps              string
	ActionLabel          string
	ExpectedLabel        string
	AddStep              string
	AddStepButton        string
	EditStep             string
	MoveUp               string
	MoveDown             string
	DeleteStep           string
	CopyHeading          string
	CopyHint             string
	CopyTitleLabel       string
	CopyButton           string

	// Sprints.
	SprintsHeading       string
	NoSprints            string
	NewSprint            string
	CreateSprintButton   string
	EditSprint           string
	SprintNameLabel      string
	GoalLabel            string
	NoGoal               string
	ColSprint            string
	ColState             string
	StartSprint          string
	CloseSprint          string
	StartedLabel         string
	ClosedLabel          string
	SprintScopeHeading   string
	NoSprintRequirements string
	AddToSprint          string
	AddToSprintButton    string
	NoSprintCandidates   string
	ClosedSprintNote     string
	RequirementLabel     string

	// Test runs and history.
	StartRun         string
	RunsHeading      string
	NoRuns           string
	RunLabel         string
	ColRun           string
	ColStartedBy     string
	ColStarted       string
	ColResults       string
	LatestRun        string
	SupersededNote   string
	ArchivedTestNote string
	BackToTest       string
	ResultLabel      string
	NoteLabel        string
	NoteHint         string
	SaveResult       string
	RecordedBy       string
	PassedCount      string
	FailedCount      string
	NotRunCount      string
	HistoryHeading   string
	NoHistory        string

	// Sprint board.
	BoardHeading   string
	NoBoard        string
	OpenBoard      string
	BoardLive      string
	BoardStopped   string
	BoardUpdated   string
	BoardNoScript  string
	BoardEmpty     string
	OtherSprints   string
	TestCountLabel string // after any count but 1
	TestCountOne   string // after a count of 1

	RoleNames        map[string]string
	PriorityNames    map[string]string
	StatusNames      map[string]string
	TestStatusNames  map[string]string
	SprintStateNames map[string]string
	OutcomeNames     map[string]string

	// Notices confirm a successful form post, keyed by notice code.
	Notices     map[string]string
	NoticeClose string

	// Confirmations of archiving and removing.
	ArchiveItemHint    string
	ConfirmArchive     string
	RemoveMemberHint   string
	ConfirmRemove      string
	DeleteStepHint     string
	ConfirmDeleteStep  string
	CloseSprintHint    string
	ConfirmCloseSprint string

	// Members page. The leads take the number of members and the project's
	// name; RoleDescriptions say what each role does, keyed by role code.
	MembersLead        string
	MembersLeadOne     string
	RoleDescriptions   map[string]string
	NoMembersInRole    string
	OnlyManagerNote    string
	ArchiveProject     string
	ProjectInfoHeading string

	// Project overview.
	DetailsHeading string
	GuideHeading   string
	GuideSteps     []string

	// Error page.
	ErrorTitle     string
	BackToProject  string
	BackToProjects string

	// Errors.
	ErrRequired     string
	ErrTooLong      string
	ErrInvalid      string
	ErrUnknownUser  string
	ErrLastManager  string
	ErrTooMany      string
	ErrActiveExists string
	ErrClosed       string
	ErrNoSteps      string
	ErrSuperseded   string
	ErrNotFound     string
	ErrForbidden    string
	ErrArchived     string
	ErrService      string

	// Storage note on /app.
	StoreLabel      string
	StorePostgres   string
	StoreMemory     string
	StoreMemoryNote string
}

// RoleDescription says what a role does, or "" for an unknown code.
func (t TrackerText) RoleDescription(code string) string {
	return t.RoleDescriptions[code]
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

// TestStatusName returns the localized name of a test status code, falling
// back to the code itself.
func (t TrackerText) TestStatusName(code string) string {
	return lookup(t.TestStatusNames, code)
}

// SprintStateName returns the localized name of a sprint state code, falling
// back to the code itself.
func (t TrackerText) SprintStateName(code string) string {
	return lookup(t.SprintStateNames, code)
}

// OutcomeName returns the localized name of a step outcome code, falling
// back to the code itself.
func (t TrackerText) OutcomeName(code string) string {
	return lookup(t.OutcomeNames, code)
}

func lookup(names map[string]string, code string) string {
	if name, ok := names[code]; ok {
		return name
	}
	return code
}

func turkishTracker() TrackerText {
	return TrackerText{
		Title:           "Projeler",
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
		TabTests:            "Test senaryoları",
		TabSprints:          "Sprintler",
		TabBoard:            "Pano",
		TabMembers:          "Üyeler",
		TabSettings:         "Ayarlar",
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
		NoRequirementsYet:    "Henüz gereksinim yok",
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

		LinkedTestsHeading: "Bağlı test senaryoları",
		NoLinkedTests:      "Bu gereksinime henüz test bağlanmadı; durumu testleri bekliyor.",
		InSprintsHeading:   "Sprintler",
		NotInSprint:        "Bu gereksinim henüz bir sprinte eklenmedi.",
		ColTests:           "Test",

		TestsHeading:         "Test senaryoları",
		NoTests:              "Henüz test senaryosu yok.",
		NoTestMatches:        "Filtreye uyan test senaryosu yok.",
		NewTest:              "Yeni test senaryosu",
		CreateTestButton:     "Test senaryosu oluştur",
		EditTest:             "Test senaryosunu düzenle",
		TestDescriptionLabel: "Ön koşullar ve test verisi",
		TestDescriptionHint:  "Testi çalıştırmadan önce hazır olması gerekenleri yazın.",
		LinkedRequirements:   "Doğruladığı gereksinimler",
		NoLinkedRequirements: "Bu test henüz bir gereksinime bağlanmadı.",
		NoRequirementChoices: "Bağlanacak etkin gereksinim yok.",
		ColSteps:             "Adım",
		StepsHeading:         "Adımlar",
		NoSteps:              "Henüz adım yok. Testi çalıştırmak için en az bir adım ekleyin.",
		ActionLabel:          "Eylem",
		ExpectedLabel:        "Beklenen sonuç",
		AddStep:              "Adım ekle",
		AddStepButton:        "Adımı ekle",
		EditStep:             "Düzenle",
		MoveUp:               "Yukarı taşı",
		MoveDown:             "Aşağı taşı",
		DeleteStep:           "Adımı sil",
		CopyHeading:          "Kopyala",
		CopyHint:             "Adımlar ve gereksinim bağlantıları yeni bir test koduyla kopyalanır.",
		CopyTitleLabel:       "Kopyanın başlığı",
		CopyButton:           "Kopya oluştur",

		SprintsHeading:       "Sprintler",
		NoSprints:            "Henüz sprint yok.",
		NewSprint:            "Yeni sprint",
		CreateSprintButton:   "Sprint oluştur",
		EditSprint:           "Sprinti düzenle",
		SprintNameLabel:      "Sprint adı",
		GoalLabel:            "Sprint hedefi",
		NoGoal:               "Hedef yazılmadı.",
		ColSprint:            "Sprint",
		ColState:             "Durum",
		StartSprint:          "Sprinti başlat",
		CloseSprint:          "Sprinti kapat",
		StartedLabel:         "Başladı",
		ClosedLabel:          "Kapandı",
		SprintScopeHeading:   "Sprintteki gereksinimler",
		NoSprintRequirements: "Bu sprintte henüz gereksinim yok.",
		AddToSprint:          "Gereksinim ekle",
		AddToSprintButton:    "Sprinte ekle",
		NoSprintCandidates:   "Eklenecek etkin gereksinim kalmadı.",
		ClosedSprintNote:     "Bu sprint kapandı ve artık değiştirilemez.",
		RequirementLabel:     "Gereksinim",

		StartRun:         "Testi çalıştır",
		RunsHeading:      "Çalıştırma geçmişi",
		NoRuns:           "Bu test henüz çalıştırılmadı.",
		RunLabel:         "Çalıştırma",
		ColRun:           "Çalıştırma",
		ColStartedBy:     "Başlatan",
		ColStarted:       "Başlangıç",
		ColResults:       "Sonuçlar",
		LatestRun:        "Son çalıştırma",
		SupersededNote:   "Bu çalıştırma geçmişte kaldı; sonuçlar yalnızca son çalıştırmaya kaydedilir.",
		ArchivedTestNote: "Test senaryosu arşivde; sonuç kaydedilemez.",
		BackToTest:       "Test senaryosuna dön",
		ResultLabel:      "Sonuç",
		NoteLabel:        "Not",
		NoteHint:         "Gözlenen gerçek sonuç veya kanıt bağlantısı.",
		SaveResult:       "Sonucu kaydet",
		RecordedBy:       "Kaydeden",
		PassedCount:      "geçti",
		FailedCount:      "kaldı",
		NotRunCount:      "bekliyor",
		HistoryHeading:   "Doğrulama geçmişi",
		NoHistory:        "Bağlı testler henüz çalıştırılmadı.",

		BoardHeading:   "Sprint panosu",
		NoBoard:        "Panoyu görmek için önce bir sprint oluşturun.",
		OpenBoard:      "Panoyu aç",
		BoardLive:      "Canlı: her 5 saniyede güncellenir.",
		BoardStopped:   "Canlı güncelleme durdu; sayfayı yenileyin.",
		BoardUpdated:   "Son güncelleme",
		BoardNoScript:  "Güncel durumu görmek için sayfayı yenileyin.",
		BoardEmpty:     "Bu sütunda gereksinim yok.",
		OtherSprints:   "Diğer sprintler",
		TestCountLabel: "test",
		TestCountOne:   "test",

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
		TestStatusNames: map[string]string{
			"not_run": "Çalıştırılmadı",
			"passed":  "Geçti",
			"failed":  "Kaldı",
		},
		SprintStateNames: map[string]string{
			"planned": "Planlandı",
			"active":  "Aktif",
			"closed":  "Kapandı",
		},
		OutcomeNames: map[string]string{
			"not_run": "Çalıştırılmadı",
			"passed":  "Geçti",
			"failed":  "Kaldı",
		},

		Notices: map[string]string{
			"project_created":     "Proje oluşturuldu.",
			"saved":               "Değişiklikler kaydedildi.",
			"archived":            "Arşivlendi. İstediğiniz zaman geri alabilirsiniz.",
			"restored":            "Arşivden çıkarıldı.",
			"member_added":        "Üye eklendi.",
			"role_changed":        "Rol değiştirildi.",
			"member_removed":      "Üye projeden çıkarıldı.",
			"epic_created":        "Epic oluşturuldu.",
			"requirement_created": "Gereksinim oluşturuldu.",
			"test_created":        "Test senaryosu oluşturuldu. Şimdi adımlarını ekleyin.",
			"test_copied":         "Test senaryosu kopyalandı.",
			"step_added":          "Adım eklendi. Sıradaki adımı yazabilirsiniz.",
			"step_removed":        "Adım silindi.",
			"run_started":         "Çalıştırma başladı. Her adımın sonucunu kaydedin.",
			"result_saved":        "Sonuç kaydedildi.",
			"sprint_created":      "Sprint oluşturuldu.",
			"sprint_started":      "Sprint başladı.",
			"sprint_closed":       "Sprint kapandı.",
			"sprint_added":        "Gereksinim sprinte eklendi.",
			"sprint_removed":      "Gereksinim sprintten çıkarıldı.",
		},
		NoticeClose: "Bildirimi kapat",

		ArchiveItemHint:    "Kayıt silinmez; listelerden gizlenir ve geri alınabilir.",
		ConfirmArchive:     "Evet, arşivle",
		RemoveMemberHint:   "Bu kişi projeye erişimini kaybeder. Daha sonra yeniden eklenebilir.",
		ConfirmRemove:      "Evet, çıkar",
		DeleteStepHint:     "Bu adım kalıcı olarak silinir. Eski çalıştırmalar değişmez.",
		ConfirmDeleteStep:  "Evet, adımı sil",
		CloseSprintHint:    "Kapanan sprint yeniden açılamaz ve değiştirilemez.",
		ConfirmCloseSprint: "Evet, sprinti kapat",

		MembersLead:    "%[2]s projesinde %[1]d kişi çalışıyor.",
		MembersLeadOne: "%[2]s projesinde %[1]d kişi çalışıyor.",
		RoleDescriptions: map[string]string{
			"pm":      "Projeyi yürütür: üyeler, epic'ler ve sprintler. Aşağıdaki işlerin hepsini de yapabilir.",
			"analyst": "Gereksinimleri ve kabul kriterlerini yazar.",
			"qa":      "Test senaryolarını yazar, çalıştırır ve sonuçları kaydeder.",
		},
		NoMembersInRole:    "Bu rolde kimse yok.",
		OnlyManagerNote:    "Tek yönetici. Rolü değiştirmek için önce başka bir yönetici ekleyin.",
		ArchiveProject:     "Projeyi arşivle",
		ProjectInfoHeading: "Ad ve açıklama",

		DetailsHeading: "Ayrıntılar",
		GuideHeading:   "Nereden başlamalı?",
		GuideSteps: []string{
			"Bir epic oluşturun: projenin ana konularından biri.",
			"Epic altına kabul kriterleriyle birlikte gereksinimler yazın.",
			"Her gereksinime adımları olan bir test senaryosu bağlayın.",
			"Gereksinimleri bir sprinte ekleyin, testleri çalıştırın ve panoyu izleyin.",
		},

		ErrorTitle:     "İşlem tamamlanamadı",
		BackToProject:  "Projeye dön",
		BackToProjects: "Projelere dön",

		ErrRequired:     "Bu alan zorunludur.",
		ErrTooLong:      "Bu alan çok uzun.",
		ErrInvalid:      "Geçerli bir seçim yapın.",
		ErrUnknownUser:  "Bu kullanıcı bulunamadı. Önce bir kez giriş yapmalı.",
		ErrLastManager:  "Projenin son yöneticisi çıkarılamaz veya rolü değiştirilemez.",
		ErrTooMany:      "Bir test senaryosu en fazla 50 adım içerebilir.",
		ErrActiveExists: "Projede zaten aktif bir sprint var; önce onu kapatın.",
		ErrClosed:       "Sprint kapandı; artık değiştirilemez.",
		ErrNoSteps:      "Testi çalıştırmadan önce en az bir adım ekleyin.",
		ErrSuperseded:   "Bu testin daha yeni bir çalıştırması var; sonucu orada kaydedin.",
		ErrNotFound:     "Kayıt bulunamadı veya erişiminiz yok.",
		ErrForbidden:    "Rolünüz bu işleme izin vermiyor.",
		ErrArchived:     "Kayıt arşivde; değiştirmeden önce arşivden çıkarın.",
		ErrService:      "Takip verilerine şu anda ulaşılamıyor. Lütfen biraz sonra tekrar deneyin.",

		StoreLabel:      "Takip verileri",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "Bellek içi",
		StoreMemoryNote: "DATABASE_URL tanımlı değil: veriler yeniden başlatmada silinir.",
	}
}

func englishTracker() TrackerText {
	return TrackerText{
		Title:           "Projects",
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
		TabTests:            "Test cases",
		TabSprints:          "Sprints",
		TabBoard:            "Board",
		TabMembers:          "Members",
		TabSettings:         "Settings",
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
		NoRequirementsYet:    "No requirements yet",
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

		LinkedTestsHeading: "Linked test cases",
		NoLinkedTests:      "No tests are linked yet, so the requirement is waiting for tests.",
		InSprintsHeading:   "Sprints",
		NotInSprint:        "This requirement is not in a sprint yet.",
		ColTests:           "Tests",

		TestsHeading:         "Test cases",
		NoTests:              "No test cases yet.",
		NoTestMatches:        "No test cases match the filter.",
		NewTest:              "New test case",
		CreateTestButton:     "Create test case",
		EditTest:             "Edit test case",
		TestDescriptionLabel: "Preconditions and test data",
		TestDescriptionHint:  "What must be in place before the test is run.",
		LinkedRequirements:   "Requirements it verifies",
		NoLinkedRequirements: "This test is not linked to a requirement yet.",
		NoRequirementChoices: "There are no active requirements to link.",
		ColSteps:             "Steps",
		StepsHeading:         "Steps",
		NoSteps:              "No steps yet. Add at least one step before running the test.",
		ActionLabel:          "Action",
		ExpectedLabel:        "Expected result",
		AddStep:              "Add a step",
		AddStepButton:        "Add step",
		EditStep:             "Edit",
		MoveUp:               "Move up",
		MoveDown:             "Move down",
		DeleteStep:           "Delete step",
		CopyHeading:          "Copy",
		CopyHint:             "Steps and requirement links are copied under a new test code.",
		CopyTitleLabel:       "Title of the copy",
		CopyButton:           "Create copy",

		SprintsHeading:       "Sprints",
		NoSprints:            "No sprints yet.",
		NewSprint:            "New sprint",
		CreateSprintButton:   "Create sprint",
		EditSprint:           "Edit sprint",
		SprintNameLabel:      "Sprint name",
		GoalLabel:            "Sprint goal",
		NoGoal:               "No goal yet.",
		ColSprint:            "Sprint",
		ColState:             "State",
		StartSprint:          "Start sprint",
		CloseSprint:          "Close sprint",
		StartedLabel:         "Started",
		ClosedLabel:          "Closed",
		SprintScopeHeading:   "Requirements in this sprint",
		NoSprintRequirements: "No requirements in this sprint yet.",
		AddToSprint:          "Add a requirement",
		AddToSprintButton:    "Add to sprint",
		NoSprintCandidates:   "Every active requirement is already in this sprint.",
		ClosedSprintNote:     "This sprint is closed and can no longer change.",
		RequirementLabel:     "Requirement",

		StartRun:         "Run test",
		RunsHeading:      "Run history",
		NoRuns:           "This test has not run yet.",
		RunLabel:         "Run",
		ColRun:           "Run",
		ColStartedBy:     "Started by",
		ColStarted:       "Started",
		ColResults:       "Results",
		LatestRun:        "Latest run",
		SupersededNote:   "This run is history; results are recorded on the latest run only.",
		ArchivedTestNote: "The test case is archived; results cannot be recorded.",
		BackToTest:       "Back to the test case",
		ResultLabel:      "Result",
		NoteLabel:        "Note",
		NoteHint:         "What actually happened, or a link to evidence.",
		SaveResult:       "Save result",
		RecordedBy:       "Recorded by",
		PassedCount:      "passed",
		FailedCount:      "failed",
		NotRunCount:      "pending",
		HistoryHeading:   "Verification history",
		NoHistory:        "No linked test has run yet.",

		BoardHeading:   "Sprint board",
		NoBoard:        "Create a sprint to see the board.",
		OpenBoard:      "Open board",
		BoardLive:      "Live: refreshes every 5 seconds.",
		BoardStopped:   "Live updates stopped; reload the page.",
		BoardUpdated:   "Updated",
		BoardNoScript:  "Reload the page to see the latest status.",
		BoardEmpty:     "No requirements in this column.",
		OtherSprints:   "Other sprints",
		TestCountLabel: "tests",
		TestCountOne:   "test",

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
		TestStatusNames: map[string]string{
			"not_run": "Not run",
			"passed":  "Passed",
			"failed":  "Failed",
		},
		SprintStateNames: map[string]string{
			"planned": "Planned",
			"active":  "Active",
			"closed":  "Closed",
		},
		OutcomeNames: map[string]string{
			"not_run": "Not run",
			"passed":  "Passed",
			"failed":  "Failed",
		},

		Notices: map[string]string{
			"project_created":     "Project created.",
			"saved":               "Changes saved.",
			"archived":            "Archived. You can restore it at any time.",
			"restored":            "Restored.",
			"member_added":        "Member added.",
			"role_changed":        "Role changed.",
			"member_removed":      "Member removed from the project.",
			"epic_created":        "Epic created.",
			"requirement_created": "Requirement created.",
			"test_created":        "Test case created. Now add its steps.",
			"test_copied":         "Test case copied.",
			"step_added":          "Step added. You can write the next one.",
			"step_removed":        "Step deleted.",
			"run_started":         "Run started. Record a result for each step.",
			"result_saved":        "Result saved.",
			"sprint_created":      "Sprint created.",
			"sprint_started":      "Sprint started.",
			"sprint_closed":       "Sprint closed.",
			"sprint_added":        "Requirement added to the sprint.",
			"sprint_removed":      "Requirement removed from the sprint.",
		},
		NoticeClose: "Dismiss message",

		ArchiveItemHint:    "Nothing is deleted. It is hidden from lists and can be restored.",
		ConfirmArchive:     "Yes, archive",
		RemoveMemberHint:   "This person loses access to the project. They can be added again later.",
		ConfirmRemove:      "Yes, remove",
		DeleteStepHint:     "This step is deleted for good. Past runs do not change.",
		ConfirmDeleteStep:  "Yes, delete step",
		CloseSprintHint:    "A closed sprint cannot be reopened or changed.",
		ConfirmCloseSprint: "Yes, close sprint",

		MembersLead:    "%[1]d people work on %[2]s.",
		MembersLeadOne: "%[1]d person works on %[2]s.",
		RoleDescriptions: map[string]string{
			"pm":      "Runs the project: members, epics and sprints. Can also do everything below.",
			"analyst": "Writes requirements and their acceptance criteria.",
			"qa":      "Writes test cases, runs them and records the results.",
		},
		NoMembersInRole:    "Nobody has this role.",
		OnlyManagerNote:    "The only manager. Add another one before changing this role.",
		ArchiveProject:     "Archive the project",
		ProjectInfoHeading: "Name and description",

		DetailsHeading: "Details",
		GuideHeading:   "Where to start",
		GuideSteps: []string{
			"Create an epic: one of the project's main topics.",
			"Write requirements under it, with acceptance criteria.",
			"Link a test case with steps to each requirement.",
			"Add requirements to a sprint, run the tests and watch the board.",
		},

		ErrorTitle:     "That did not work",
		BackToProject:  "Back to the project",
		BackToProjects: "Back to projects",

		ErrRequired:     "This field is required.",
		ErrTooLong:      "This field is too long.",
		ErrInvalid:      "Choose a valid option.",
		ErrUnknownUser:  "No such user. They must sign in once first.",
		ErrLastManager:  "The project's last manager cannot be removed or demoted.",
		ErrTooMany:      "A test case can have at most 50 steps.",
		ErrActiveExists: "The project already has an active sprint; close it first.",
		ErrClosed:       "The sprint is closed and can no longer change.",
		ErrNoSteps:      "Add at least one step before running the test.",
		ErrSuperseded:   "A newer run of this test exists; record results there.",
		ErrNotFound:     "Not found, or you do not have access.",
		ErrForbidden:    "Your role does not allow this action.",
		ErrArchived:     "This record is archived; restore it before changing it.",
		ErrService:      "Tracker data is unavailable right now. Please try again shortly.",

		StoreLabel:      "Tracker data",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "In memory",
		StoreMemoryNote: "DATABASE_URL is not set: data is lost on restart.",
	}
}
