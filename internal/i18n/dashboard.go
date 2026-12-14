package i18n

import "fmt"

// DashboardText holds the copy for the home page at "/", the project
// summaries it shares with the project overview, and the sign-in intro that
// describes CEE Tracker to signed-out visitors.
type DashboardText struct {
	Title         string
	NewProject    string
	OpenProject   string
	EmptyTitle    string
	EmptyBody     string
	NotConfigured string

	// The sentence under the title. Formats take the number of projects, the
	// name of the only failing project, or the number of failing projects.
	OneProject   string
	ManyProjects string
	OneFailing   string
	ManyFailing  string
	NoneFailing  string

	// Project status headlines; the formats take a requirement count.
	HeadlineFailedOne  string
	HeadlineFailedMany string
	HeadlineWaiting    string
	HeadlineVerified   string
	HeadlineEmpty      string
	// CountNames name a status after a number, as in "2 verified".
	CountNames map[string]string
	// VerifiedOf takes the verified and the total number of requirements.
	VerifiedOf string

	MemberOne     string
	MemberMany    string
	MembersMore   string
	You           string
	ManageMembers string
	SeeMembers    string

	SprintHeading string
	SprintRunning string // follows the sprint's name
	SprintNone    string
	OpenBoard     string
	OpenSprints   string
	StartedLabel  string

	// Next steps, keyed by tracker.NextStepKind code.
	NextHeading string
	NextNotes   map[string]string
	NextActions map[string]string
	// NextMoreOne and NextMoreMany count the steps left out of a short list;
	// the second takes their number.
	NextMoreOne  string
	NextMoreMany string
	NextDone     string
	NextEmpty    string

	IntroTitle  string
	IntroPoints []IntroPoint
}

// IntroPoint is one feature listed beside the sign-in form.
type IntroPoint struct {
	Title string
	Body  string
}

// Summary describes the user's projects in one line: how many there are and
// which need work. failing holds the names of projects with failures.
func (t DashboardText) Summary(total int, failing []string) string {
	count := fmt.Sprintf(t.ManyProjects, total)
	if total == 1 {
		count = t.OneProject
	}
	switch len(failing) {
	case 0:
		return count + " " + t.NoneFailing
	case 1:
		return count + " " + fmt.Sprintf(t.OneFailing, failing[0])
	default:
		return count + " " + fmt.Sprintf(t.ManyFailing, len(failing))
	}
}

// Headline says how a project stands, most urgent fact first.
func (t DashboardText) Headline(verified, failed, waiting int) string {
	switch {
	case failed == 1:
		return t.HeadlineFailedOne
	case failed > 1:
		return fmt.Sprintf(t.HeadlineFailedMany, failed)
	case waiting > 0:
		return fmt.Sprintf(t.HeadlineWaiting, waiting)
	case verified > 0:
		return t.HeadlineVerified
	default:
		return t.HeadlineEmpty
	}
}

// Members says how many members a project has.
func (t DashboardText) Members(n int) string {
	if n == 1 {
		return t.MemberOne
	}
	return fmt.Sprintf(t.MemberMany, n)
}

// MoreSteps says how many requirements a shortened list of next steps leaves
// out.
func (t DashboardText) MoreSteps(n int) string {
	if n == 1 {
		return t.NextMoreOne
	}
	return fmt.Sprintf(t.NextMoreMany, n)
}

func turkishDashboard() DashboardText {
	return DashboardText{
		Title:         "Projeleriniz",
		NewProject:    "Yeni proje",
		OpenProject:   "Projeyi aç",
		EmptyTitle:    "İlk projenizi oluşturun",
		EmptyBody:     "Bir proje açın; gereksinim, test ve sprintlerinizi oraya ekleyin. Projeyi oluşturan kişi proje yöneticisi olur.",
		NotConfigured: "Takip sistemi yapılandırılmadı.",

		OneProject:   "1 proje.",
		ManyProjects: "%d proje.",
		OneFailing:   "Düzeltme bekleyen: %s.",
		ManyFailing:  "%d projede düzeltme gerekiyor.",
		NoneFailing:  "Başarısız gereksinim yok.",

		HeadlineFailedOne:  "Düzeltme gerekiyor: 1 gereksinim başarısız",
		HeadlineFailedMany: "Düzeltme gerekiyor: %d gereksinim başarısız",
		HeadlineWaiting:    "Sürüyor: %d gereksinim test bekliyor",
		HeadlineVerified:   "Tamam: tüm gereksinimler doğrulandı",
		HeadlineEmpty:      "Başlamadı: henüz gereksinim yok",
		CountNames: map[string]string{
			"verified": "doğrulandı",
			"failed":   "başarısız",
			"waiting":  "test bekliyor",
		},
		VerifiedOf: "%d / %d doğrulandı",

		MemberOne:     "1 üye",
		MemberMany:    "%d üye",
		MembersMore:   "%d kişi daha",
		You:           "(siz)",
		ManageMembers: "Üyeleri yönet",
		SeeMembers:    "Üyeleri ve rolleri gör",

		SprintHeading: "Aktif sprint",
		SprintRunning: "sürüyor.",
		SprintNone:    "Çalışan sprint yok.",
		OpenBoard:     "Panoyu aç",
		OpenSprints:   "Sprintlere git",
		StartedLabel:  "Oluşturulma",

		NextHeading: "Sırada ne var",
		NextNotes: map[string]string{
			"failed":     "Başarısız adım",
			"write_test": "Henüz test senaryosu yok",
			"run_test":   "Test henüz çalıştırılmadı",
			"finish_run": "Çalıştırma tamamlanmadı",
		},
		NextActions: map[string]string{
			"failed":     "Sonucu gör",
			"write_test": "Test yaz",
			"run_test":   "Testi aç",
			"finish_run": "Devam et",
		},
		NextMoreOne:  "1 gereksinim daha",
		NextMoreMany: "%d gereksinim daha",
		NextDone:     "Yapılacak bir şey kalmadı; tüm gereksinimler doğrulandı.",
		NextEmpty:    "Bir epic oluşturup ilk gereksinimi ekleyin.",

		IntroTitle: "Gereksinimden kanıta",
		IntroPoints: []IntroPoint{
			{Title: "Gereksinim, test, sprint", Body: "Epikleri, kabul ölçütlü gereksinimleri ve adım adım testleri tek yerde tutun."},
			{Title: "Durum test sonuçlarından gelir", Body: "Bir adım başarısız olursa gereksinim de başarısız olur; tüm testler geçerse doğrulanır."},
			{Title: "Canlı sprint panosu", Body: "Pano her 5 saniyede güncellenir; ekip rollerle (yönetici, analist, QA) çalışır."},
		},
	}
}

func englishDashboard() DashboardText {
	return DashboardText{
		Title:         "Your projects",
		NewProject:    "New project",
		OpenProject:   "Open project",
		EmptyTitle:    "Create your first project",
		EmptyBody:     "Start a project, then add its requirements, tests and sprints. Whoever creates a project becomes its manager.",
		NotConfigured: "The tracker isn't configured.",

		OneProject:   "1 project.",
		ManyProjects: "%d projects.",
		OneFailing:   "%s needs work.",
		ManyFailing:  "%d need work.",
		NoneFailing:  "No requirement has failed.",

		HeadlineFailedOne:  "Needs work: 1 requirement failed",
		HeadlineFailedMany: "Needs work: %d requirements failed",
		HeadlineWaiting:    "In progress: %d waiting for tests",
		HeadlineVerified:   "Done: every requirement is verified",
		HeadlineEmpty:      "Not started: no requirements yet",
		CountNames: map[string]string{
			"verified": "verified",
			"failed":   "failed",
			"waiting":  "waiting for tests",
		},
		VerifiedOf: "%d of %d verified",

		MemberOne:     "1 member",
		MemberMany:    "%d members",
		MembersMore:   "%d more",
		You:           "(you)",
		ManageMembers: "Manage members",
		SeeMembers:    "See members and roles",

		SprintHeading: "Current sprint",
		SprintRunning: "is running.",
		SprintNone:    "No sprint is running.",
		OpenBoard:     "Open board",
		OpenSprints:   "Go to sprints",
		StartedLabel:  "Created",

		NextHeading: "What to do next",
		NextNotes: map[string]string{
			"failed":     "Failed at step",
			"write_test": "Has no test case yet",
			"run_test":   "Test not run yet",
			"finish_run": "Test run not finished",
		},
		NextActions: map[string]string{
			"failed":     "See the run",
			"write_test": "Write a test",
			"run_test":   "Open the test",
			"finish_run": "Continue",
		},
		NextMoreOne:  "1 more requirement",
		NextMoreMany: "%d more requirements",
		NextDone:     "Nothing left to do; every requirement is verified.",
		NextEmpty:    "Create an epic and add the first requirement.",

		IntroTitle: "From requirement to proof",
		IntroPoints: []IntroPoint{
			{Title: "Requirements, tests, sprints", Body: "Keep epics, requirements with acceptance criteria, and step-by-step tests in one place."},
			{Title: "Status comes from test results", Body: "If a step fails, its requirement fails; when every test passes, it's verified."},
			{Title: "Live sprint board", Body: "The board refreshes every 5 seconds, and the team works in roles: manager, analyst and QA."},
		},
	}
}
