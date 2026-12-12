package i18n

// DashboardText holds the copy for the dashboard at "/" and the sign-in
// intro that describes CEE Tracker to signed-out visitors.
type DashboardText struct {
	Greeting       string
	Lead           string
	NewProject     string
	TotalVerified  string
	TotalFailed    string
	TotalWaiting   string
	TotalRuns      string
	OfTotal        string
	SprintsHeading string
	SprintsEmpty   string
	OpenBoard      string
	Requirements   string
	AttentionTitle string
	AttentionEmpty string
	FailedAtStep   string
	RunsTitle      string
	RunsEmpty      string
	ProjectsTitle  string
	EmptyTitle     string
	EmptyBody      string
	NotConfigured  string
	ProgressLabel  string

	IntroTitle  string
	IntroPoints []IntroPoint
}

// IntroPoint is one feature listed beside the sign-in form.
type IntroPoint struct {
	Title string
	Body  string
}

func turkishDashboard() DashboardText {
	return DashboardText{
		Greeting:       "Merhaba",
		Lead:           "Projelerinizdeki gereksinimlerin test sonuçlarına göre durumu.",
		NewProject:     "Yeni proje",
		TotalVerified:  "Doğrulandı",
		TotalFailed:    "Başarısız",
		TotalWaiting:   "Test bekliyor",
		TotalRuns:      "Bu haftaki test koşuları",
		OfTotal:        "/",
		SprintsHeading: "Aktif sprintler",
		SprintsEmpty:   "Çalışan sprint yok. Bir projenin Sprintler sekmesinden başlatın.",
		OpenBoard:      "Panoyu aç",
		Requirements:   "gereksinim",
		AttentionTitle: "İlgilenilmesi gerekenler",
		AttentionEmpty: "Başarısız gereksinim yok.",
		FailedAtStep:   "başarısız adım",
		RunsTitle:      "Son test koşuları",
		RunsEmpty:      "Henüz test koşusu yok.",
		ProjectsTitle:  "Projeleriniz",
		EmptyTitle:     "İlk projenizi oluşturun",
		EmptyBody:      "Bir proje açın; gereksinim, test ve sprintlerinizi oraya ekleyin. Projeyi oluşturan kişi proje yöneticisi olur.",
		NotConfigured:  "Takip sistemi yapılandırılmadı.",
		ProgressLabel:  "Sprint ilerlemesi",
		IntroTitle:     "Gereksinimden kanıta",
		IntroPoints: []IntroPoint{
			{Title: "Gereksinim, test, sprint", Body: "Epikleri, kabul ölçütlü gereksinimleri ve adım adım testleri tek yerde tutun."},
			{Title: "Durum test sonuçlarından gelir", Body: "Bir adım başarısız olursa gereksinim de başarısız olur; tüm testler geçerse doğrulanır."},
			{Title: "Canlı sprint panosu", Body: "Pano her 5 saniyede güncellenir; ekip rollerle (yönetici, analist, QA) çalışır."},
		},
	}
}

func englishDashboard() DashboardText {
	return DashboardText{
		Greeting:       "Hello",
		Lead:           "Where your requirements stand, according to their test results.",
		NewProject:     "New project",
		TotalVerified:  "Verified",
		TotalFailed:    "Failed",
		TotalWaiting:   "Waiting for tests",
		TotalRuns:      "Test runs this week",
		OfTotal:        "of",
		SprintsHeading: "Active sprints",
		SprintsEmpty:   "No sprint is running. Start one from a project's Sprints tab.",
		OpenBoard:      "Open board",
		Requirements:   "requirements",
		AttentionTitle: "Needs attention",
		AttentionEmpty: "No requirement has failed.",
		FailedAtStep:   "failed at step",
		RunsTitle:      "Recent test runs",
		RunsEmpty:      "No test runs yet.",
		ProjectsTitle:  "Your projects",
		EmptyTitle:     "Create your first project",
		EmptyBody:      "Start a project, then add its requirements, tests and sprints. Whoever creates a project becomes its manager.",
		NotConfigured:  "The tracker isn't configured.",
		ProgressLabel:  "Sprint progress",
		IntroTitle:     "From requirement to proof",
		IntroPoints: []IntroPoint{
			{Title: "Requirements, tests, sprints", Body: "Keep epics, requirements with acceptance criteria, and step-by-step tests in one place."},
			{Title: "Status comes from test results", Body: "If a step fails, its requirement fails; when every test passes, it's verified."},
			{Title: "Live sprint board", Body: "The board refreshes every 5 seconds, and the team works in roles: manager, analyst and QA."},
		},
	}
}
