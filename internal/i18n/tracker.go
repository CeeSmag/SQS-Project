package i18n

// TrackerText holds the copy for the requirements, sprint and test tracker
// pages. It is kept apart from Bundle's showcase fields so the tracker can
// grow milestone by milestone without crowding the rest of the catalogue.
type TrackerText struct {
	Title            string
	Subtitle         string
	ProjectsHeading  string
	NoProjects       string
	NewProject       string
	NameLabel        string
	DescriptionLabel string
	CreateButton     string
	ColProject       string
	ColRole          string
	ColMembers       string
	ColCreated       string
	YourRole         string
	MembersHeading   string
	ColMember        string
	ColEmail         string
	LocalUser        string
	NoDescription    string
	ComingNextTitle  string
	ComingNext       string
	RoleNames        map[string]string
	ErrRequired      string
	ErrTooLong       string
	ErrNotFound      string
	ErrForbidden     string
	ErrService       string
	StoreLabel       string
	StorePostgres    string
	StoreMemory      string
	StoreMemoryNote  string
}

// RoleName returns the localized name of a role code ("pm", "analyst", "qa"),
// falling back to the code itself.
func (t TrackerText) RoleName(code string) string {
	if name, ok := t.RoleNames[code]; ok {
		return name
	}
	return code
}

func turkishTracker() TrackerText {
	return TrackerText{
		Title:            "Gereksinim, Sprint ve Test Takibi",
		Subtitle:         "Projeleri, gereksinimleri, test senaryolarını ve sprintleri tek yerden izleyin.",
		ProjectsHeading:  "Projelerim",
		NoProjects:       "Henüz bir projeniz yok. İlk projeyi oluşturun; yönetici rolü size atanır.",
		NewProject:       "Yeni proje",
		NameLabel:        "Proje adı",
		DescriptionLabel: "Açıklama",
		CreateButton:     "Projeyi oluştur",
		ColProject:       "Proje",
		ColRole:          "Rolünüz",
		ColMembers:       "Üye",
		ColCreated:       "Oluşturulma",
		YourRole:         "Rolünüz",
		MembersHeading:   "Üyeler",
		ColMember:        "Ad",
		ColEmail:         "E-posta",
		LocalUser:        "Yerel kullanıcı (giriş kapalı)",
		NoDescription:    "Açıklama eklenmedi.",
		ComingNextTitle:  "Sıradaki adımlar",
		ComingNext:       "Epic, gereksinim, test senaryosu ve sprint ekranları sonraki aşamalarda bu sayfaya eklenecek.",
		RoleNames: map[string]string{
			"pm":      "Proje Yöneticisi",
			"analyst": "İş Analisti",
			"qa":      "QA Analisti",
		},
		ErrRequired:     "Bu alan zorunludur.",
		ErrTooLong:      "Bu alan çok uzun.",
		ErrNotFound:     "Kayıt bulunamadı veya erişiminiz yok.",
		ErrForbidden:    "Rolünüz bu işleme izin vermiyor.",
		ErrService:      "Takip verilerine şu anda ulaşılamıyor. Lütfen biraz sonra tekrar deneyin.",
		StoreLabel:      "Takip verileri",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "Bellek içi",
		StoreMemoryNote: "DATABASE_URL tanımlı değil: veriler yeniden başlatmada silinir.",
	}
}

func englishTracker() TrackerText {
	return TrackerText{
		Title:            "Requirements, Sprint and Test Tracker",
		Subtitle:         "Track projects, requirements, test cases and sprints in one place.",
		ProjectsHeading:  "My projects",
		NoProjects:       "You have no projects yet. Create the first one; you become its manager.",
		NewProject:       "New project",
		NameLabel:        "Project name",
		DescriptionLabel: "Description",
		CreateButton:     "Create project",
		ColProject:       "Project",
		ColRole:          "Your role",
		ColMembers:       "Members",
		ColCreated:       "Created",
		YourRole:         "Your role",
		MembersHeading:   "Members",
		ColMember:        "Name",
		ColEmail:         "Email",
		LocalUser:        "Local user (login off)",
		NoDescription:    "No description yet.",
		ComingNextTitle:  "Coming next",
		ComingNext:       "Epic, requirement, test case and sprint screens are added to this page in the next milestones.",
		RoleNames: map[string]string{
			"pm":      "Project Manager",
			"analyst": "Business Analyst",
			"qa":      "QA Analyst",
		},
		ErrRequired:     "This field is required.",
		ErrTooLong:      "This field is too long.",
		ErrNotFound:     "Not found, or you do not have access.",
		ErrForbidden:    "Your role does not allow this action.",
		ErrService:      "Tracker data is unavailable right now. Please try again shortly.",
		StoreLabel:      "Tracker data",
		StorePostgres:   "PostgreSQL",
		StoreMemory:     "In memory",
		StoreMemoryNote: "DATABASE_URL is not set: data is lost on restart.",
	}
}
