package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/cempack/epi/internal/epitech"
	"github.com/cempack/epi/internal/scaffold"
	"github.com/cempack/epi/internal/subjects"
	"github.com/cempack/epi/internal/workspace"
)

// pickProject resolves a query to a single project, falling back to an
// interactive selector when query is empty or ambiguous.
func pickProject(mods []*workspace.Module, query, title string) (*workspace.Project, error) {
	var pool []*workspace.Project
	if query != "" {
		// The dashboard hands over the selected project's path: two projects
		// can share a name across modules.
		for _, m := range mods {
			for _, p := range m.Projects {
				if p.Path == query {
					return p, nil
				}
			}
		}
		hits := workspace.FindProjects(mods, query)
		if len(hits) == 1 {
			return hits[0], nil
		}
		if len(hits) > 1 {
			pool = hits
		} else {
			return nil, fmt.Errorf("no project matches %q", query)
		}
	} else {
		for _, m := range mods {
			pool = append(pool, m.Projects...)
		}
		sort.SliceStable(pool, func(i, j int) bool {
			return pool[i].LatestActivity().After(pool[j].LatestActivity())
		})
	}
	if len(pool) == 0 {
		return nil, errors.New("no projects found")
	}
	var opts []huh.Option[string]
	for _, p := range pool {
		label := sText.Render(fmt.Sprintf("%-18s", truncate(p.Name, 18))) +
			sMuted.Render(fmt.Sprintf("%-22s", truncate(p.Module.Dir, 22))) +
			sFaint.Render(Ago(p.LatestActivity()))
		opts = append(opts, huh.NewOption(label, p.Path))
	}
	var choice string
	if err := form(huh.NewGroup(
		huh.NewSelect[string]().
			Title(title).
			Options(opts...).
			Value(&choice).
			Height(min(len(opts)+2, 14)),
	)).Run(); err != nil {
		return nil, quiet(err)
	}
	for _, p := range pool {
		if p.Path == choice {
			return p, nil
		}
	}
	return nil, errCancelled
}

// projectAtCwd returns the project containing the current working directory, if any.
func projectAtCwd(mods []*workspace.Module) *workspace.Project {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}
	return projectAt(mods, cwd)
}

// projectAt returns the project containing dir, if any. A path through a
// symlink matches the project it leads to.
func projectAt(mods []*workspace.Module, dir string) *workspace.Project {
	dir, _ = filepath.Abs(dir)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	for _, m := range mods {
		for _, p := range m.Projects {
			for _, d := range []string{dir, real} {
				if d == p.Path || strings.HasPrefix(d, p.Path+string(filepath.Separator)) {
					return p
				}
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- subject

// RunSubject files one or more subjects (from explicit paths or ~/Downloads)
// into a project's module/subjects/ folder, letting you pick or customize the kind.
func RunSubject(root, projectQuery string, files []string) error {
	say("\n " + Header("file subjects") + "\n")
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var proj *workspace.Project
	if projectQuery == "" {
		proj = projectAtCwd(mods)
	}
	if proj == nil {
		proj, err = pickProject(mods, projectQuery, "Which project?")
		if err != nil {
			return err
		}
	}

	slug := proj.Name
	if r, err := epitech.Parse(proj.Git.Remote); err == nil {
		slug = r.Slug
	}

	var sources []subjects.Candidate
	if len(files) > 0 {
		for _, f := range files {
			abs, err := sourceFile(f)
			if err != nil {
				return err
			}
			title := subjects.Title(abs)
			sources = append(sources, subjects.Candidate{
				Path:  abs,
				Title: title,
				Kind:  epitech.SubjectKind(filepath.Base(abs), strings.Join(title, " ")),
				Match: true,
			})
		}
	} else {
		var cands []subjects.Candidate
		spin("Scanning "+tilde(subjects.Downloads()), func() {
			cands = subjects.Find(subjects.Downloads(), slug, 90*24*time.Hour, 50)
		})
		if len(cands) == 0 {
			say(sMuted.Render("  no subject files found in " + tilde(subjects.Downloads())))
			return nil
		}
		var opts []huh.Option[string]
		var picked []string
		for _, c := range cands {
			base := filepath.Base(c.Path)
			ext := strings.ToLower(filepath.Ext(base))
			label := sText.Render(base)
			if c.Match {
				label += sMuted.Render("  →  " + epitech.SubjectFile(proj.Name, c.Kind, ext))
			} else if len(c.Title) > 0 {
				label += sFaint.Render("  " + truncate(c.Title[0], 30))
			}
			opt := huh.NewOption(label, c.Path)
			if c.Match {
				opt = opt.Selected(true)
				picked = append(picked, c.Path)
			}
			opts = append(opts, opt)
		}
		if err := form(huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Subjects for " + proj.Name).
				Description("Files will be moved into " + tilde(filepath.Join(proj.Module.Path, "subjects"))).
				Options(opts...).
				Value(&picked).
				Height(min(len(opts)+2, 14)),
		)).Run(); err != nil {
			return quiet(err)
		}
		if len(picked) == 0 {
			say(sFaint.Render("  nothing selected"))
			return nil
		}
		for _, p := range picked {
			for _, c := range cands {
				if c.Path == p {
					sources = append(sources, c)
					break
				}
			}
		}
	}

	subjDir := filepath.Join(proj.Module.Path, "subjects")
	for _, c := range sources {
		kind := c.Kind
		const customKind = "\x00custom"
		var kindOpts []huh.Option[string]
		for _, k := range epitech.KnownKinds {
			ext := strings.ToLower(filepath.Ext(c.Path))
			if ext == "" {
				ext = ".pdf"
			}
			lbl := fmt.Sprintf("%-10s %s", epitech.SubjectLabel(k), sMuted.Render(epitech.SubjectFile(proj.Name, k, ext)))
			kindOpts = append(kindOpts, huh.NewOption(lbl, k))
		}
		kindOpts = append(kindOpts, huh.NewOption("custom suffix…", customKind))

		if err := form(huh.NewGroup(
			huh.NewSelect[string]().
				Title("Kind for " + filepath.Base(c.Path)).
				Description("Detected: " + epitech.SubjectLabel(c.Kind)).
				Options(kindOpts...).
				Value(&kind).
				Height(min(len(kindOpts)+2, 12)),
		)).Run(); err != nil {
			return quiet(err)
		}
		if kind == customKind {
			var custom string
			if err := form(huh.NewGroup(
				huh.NewInput().
					Title("Custom suffix").
					Placeholder("e.g. v2, protocol, guidelines").
					Value(&custom).
					Validate(func(s string) error {
						if epitech.Snake(s) == "" {
							return errors.New("enter at least one letter or digit")
						}
						return nil
					}),
			)).Run(); err != nil {
				return quiet(err)
			}
			kind = epitech.Snake(custom)
		}

		ext := strings.ToLower(filepath.Ext(c.Path))
		if ext == "" {
			ext = ".pdf"
		}
		dst := filepath.Join(subjDir, epitech.SubjectFile(proj.Name, kind, ext))
		if samePath(c.Path, dst) {
			say(sMuted.Render("  ● already filed as ") + sText.Render(tilde(dst)))
			continue
		}
		if workspace.Exists(dst) {
			if subjects.SameFile(c.Path, dst) {
				rm := true
				if err := form(huh.NewGroup(
					huh.NewConfirm().
						Title(filepath.Base(dst) + " is already filed with identical content").
						Description("Remove the duplicate in " + tilde(filepath.Dir(c.Path)) + "?").
						Value(&rm),
				)).Run(); err != nil {
					return quiet(err)
				}
				if rm {
					if err := os.Remove(c.Path); err != nil {
						say(sRed.Render("  ✗ ") + err.Error())
					} else {
						say(sGreen.Render("  ✓ removed duplicate ") + sText.Render(filepath.Base(c.Path)))
					}
				}
				continue
			}
			var clash string
			if err := form(huh.NewGroup(
				huh.NewSelect[string]().
					Title(filepath.Base(dst)+" already exists (different content)").
					Options(
						huh.NewOption("Replace existing "+filepath.Base(dst), "replace"),
						huh.NewOption("Keep both ("+filepath.Base(nextAvailablePath(dst))+")", "keep"),
						huh.NewOption("Skip", "skip"),
					).
					Value(&clash),
			)).Run(); err != nil {
				return quiet(err)
			}
			switch clash {
			case "replace":
				if err := subjects.Replace(c.Path, dst); err != nil {
					say(sRed.Render("  ✗ ") + err.Error())
				} else {
					say(sGreen.Render("  ✓ replaced ") + sText.Render(tilde(dst)))
				}
			case "keep":
				alt := nextAvailablePath(dst)
				if err := subjects.Move(c.Path, alt); err != nil {
					say(sRed.Render("  ✗ ") + err.Error())
				} else {
					say(sGreen.Render("  ✓ filed ") + sText.Render(tilde(alt)))
				}
			}
			continue
		}

		if err := subjects.Move(c.Path, dst); err != nil {
			say(sRed.Render("  ✗ ") + err.Error())
			continue
		}
		say(sGreen.Render("  ✓ filed ") + sText.Render(tilde(dst)))
	}
	say("")
	return nil
}

// sourceFile resolves a subject path given on the command line. Only regular
// files can be filed: a directory would be renamed into subjects/ whole.
func sourceFile(f string) (string, error) {
	abs, err := filepath.Abs(f)
	if err != nil {
		return "", fmt.Errorf("file not found: %s", f)
	}
	info, err := os.Stat(abs)
	switch {
	case err != nil:
		return "", fmt.Errorf("file not found: %s", f)
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("not a file: %s", f)
	}
	return abs, nil
}

// samePath reports whether a and b are the same file on disk, so filing a
// subject onto itself never deletes it as a duplicate.
func samePath(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}

// --------------------------------------------------------------- bootstrap

// RunBootstrap initializes or tidies <project>/bootstrap/ (directory,
// .gitignore rules, and opening/filing the bootstrap PDF).
func RunBootstrap(root, projectQuery string) error {
	say("\n " + Header("bootstrap") + "\n")
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var proj *workspace.Project
	if projectQuery == "" {
		proj = projectAtCwd(mods)
	}
	if proj == nil {
		proj, err = pickProject(mods, projectQuery, "Bootstrap for which project?")
		if err != nil {
			return err
		}
	}

	bdir := filepath.Join(proj.Path, scaffold.Dir)
	if scaffold.IsSetUp(proj.Path) {
		say(sMuted.Render("  ● already set up ") + sText.Render(tilde(bdir)))
	} else {
		written, err := scaffold.Bootstrap(proj.Path)
		if err != nil {
			return err
		}
		for _, f := range written {
			say(sGreen.Render("  ✓ created ") + sText.Render(f))
		}

		// bootstrap/.gitignore already skips its build files; the whole folder
		// can stay out of the delivery repository too.
		ignoreAll := false
		if err := form(huh.NewGroup(
			huh.NewConfirm().
				Title("Keep bootstrap/ out of git entirely?").
				Description("Adds /bootstrap/ to the project's .gitignore. Its build files are ignored either way.").
				Affirmative("Yes").
				Negative("No").
				Value(&ignoreAll),
		)).Run(); err != nil {
			return quiet(err)
		}
		if ignoreAll {
			if added, err := ensureGitignoreLines(proj.Path, []string{"/bootstrap/"}); err != nil {
				say(sRed.Render("  ✗ couldn't update .gitignore: ") + err.Error())
			} else if added > 0 {
				say(sGreen.Render("  ✓ added /bootstrap/ to .gitignore"))
			}
		}
	}

	// Clean any stray binaries already sitting inside bootstrap/.
	if len(proj.Bootstrap.Binaries) > 0 {
		clean := true
		if err := form(huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("Remove %d compiled binary file(s) in bootstrap/?", len(proj.Bootstrap.Binaries))).
				Value(&clean),
		)).Run(); err == nil && clean {
			for _, bin := range proj.Bootstrap.Binaries {
				if os.Remove(bin) == nil {
					say(sGreen.Render("  ✓ removed ") + sText.Render(filepath.Base(bin)))
				}
			}
		}
	}

	// Open bootstrap PDF if present, or hint to file it.
	if s := proj.BootstrapSubject(); s != nil {
		openNow := true
		if err := form(huh.NewGroup(
			huh.NewConfirm().Title("Open " + s.Name + "?").Value(&openNow),
		)).Run(); err == nil && openNow {
			sayOpened(s.Path)
		}
	} else {
		say(sMuted.Render("  no bootstrap PDF filed yet — run ") + sText.Render("epi subject "+proj.Name))
	}
	say("\n  " + sMuted.Render("jump in with ") + sText.Render("epi cd "+proj.Name+"/b") + "\n")
	return nil
}

func ensureGitignoreLines(repoPath string, want []string) (int, error) {
	giPath := filepath.Join(repoPath, ".gitignore")
	existing, err := os.ReadFile(giPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		have[strings.TrimSpace(line)] = true
	}
	var add []string
	for _, w := range want {
		if !have[w] {
			add = append(add, w)
		}
	}
	if len(add) == 0 {
		return 0, nil
	}
	f, err := os.OpenFile(giPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	var b strings.Builder
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		b.WriteString("\n")
	}
	for _, line := range add {
		b.WriteString(line + "\n")
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	return len(add), nil
}

// ------------------------------------------------------------------- open

// RunOpen opens a project's subject PDF from the CLI (`epi open sudo kickoff`).
// With files, each opened subject is also shown selected in the file manager.
func RunOpen(root, projectQuery, kindQuery string, files bool) error {
	open := func(path string) bool {
		ok := sayOpened(path)
		if files {
			say("  " + revealFlash(path))
		}
		return ok
	}
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var proj *workspace.Project
	if projectQuery == "" {
		proj = projectAtCwd(mods)
	}
	if proj == nil {
		proj, err = pickProject(mods, projectQuery, "Open subject for which project?")
		if err != nil {
			return err
		}
	}
	if len(proj.Subjects) == 0 {
		return fmt.Errorf("no subjects filed for %s (run: epi subject %s)", proj.Name, proj.Name)
	}
	if kindQuery == "all" {
		for _, s := range proj.Subjects {
			open(s.Path)
		}
		return nil
	}
	if kindQuery != "" {
		s := proj.SubjectByKind(kindQuery)
		if s == nil {
			var have []string
			for _, x := range proj.Subjects {
				have = append(have, x.Label)
			}
			return fmt.Errorf("no %q subject for %s (available: %s)", kindQuery, proj.Name, strings.Join(have, ", "))
		}
		open(s.Path)
		return nil
	}
	if len(proj.Subjects) == 1 {
		open(proj.Subjects[0].Path)
		return nil
	}
	var opts []huh.Option[string]
	for _, s := range proj.Subjects {
		opts = append(opts, huh.NewOption(kindBadge(s.Kind)+" "+sText.Render(s.Name), s.Path))
	}
	var choice string
	if err := form(huh.NewGroup(
		huh.NewSelect[string]().Title("Subjects for " + proj.Name).Options(opts...).Value(&choice),
	)).Run(); err != nil {
		return quiet(err)
	}
	open(choice)
	return nil
}

// sayOpened opens path and says whether it worked.
func sayOpened(path string) bool {
	if err := openFile(path); err != nil {
		say(sRed.Render("  ✗ couldn't open ") + sText.Render(filepath.Base(path)) + sMuted.Render(": "+err.Error()))
		return false
	}
	say(sGreen.Render("  ✓ opened ") + sText.Render(filepath.Base(path)))
	return true
}

// ------------------------------------------------------------------- docs

// RunDocs opens a reference document from <root>/docs/.
func RunDocs(root, query string) error {
	docs := workspace.ScanDocs(root)
	if len(docs) == 0 {
		return fmt.Errorf("no documents in %s", tilde(filepath.Join(root, "docs")))
	}
	if query != "" {
		q := epitech.Squash(query)
		var hits []string
		for _, d := range docs {
			if strings.Contains(epitech.Squash(filepath.Base(d)), q) {
				hits = append(hits, d)
			}
		}
		if len(hits) == 1 {
			sayOpened(hits[0])
			return nil
		}
		if len(hits) > 1 {
			docs = hits
		} else {
			return fmt.Errorf("no doc matches %q", query)
		}
	}
	if len(docs) == 1 {
		sayOpened(docs[0])
		return nil
	}
	var opts []huh.Option[string]
	for _, d := range docs {
		opts = append(opts, huh.NewOption(filepath.Base(d), d))
	}
	var choice string
	if err := form(huh.NewGroup(
		huh.NewSelect[string]().Title("Epitech docs").Options(opts...).Value(&choice),
	)).Run(); err != nil {
		return quiet(err)
	}
	sayOpened(choice)
	return nil
}

// ----------------------------------------------------------------- search

// RunSearch runs full-text search across every filed subject and reference doc.
func RunSearch(root, query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("usage: epi search <query>")
	}
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var targets []subjects.SearchTarget
	seen := map[string]bool{}
	for _, m := range mods {
		for _, s := range m.Subjects {
			if seen[s] {
				continue
			}
			seen[s] = true
			targets = append(targets, subjects.SearchTarget{
				Owner: m.Tek + "/" + m.Dir,
				Label: filepath.Base(s),
				Path:  s,
			})
		}
	}
	for _, d := range workspace.ScanDocs(root) {
		targets = append(targets, subjects.SearchTarget{
			Owner: "docs",
			Label: filepath.Base(d),
			Path:  d,
		})
	}
	var hits []subjects.SearchHit
	spin(fmt.Sprintf("Searching %d documents for %q", len(targets), query), func() {
		hits = subjects.Search(targets, query)
	})
	say("")
	say(" " + Header("search") + "  " + sMuted.Render(fmt.Sprintf("%q · %d file(s)", query, len(hits))))
	say(" " + Rule(min(TermWidth()-2, 64)))
	if len(hits) == 0 {
		say("  " + sMuted.Render("no matches found") + "\n")
		return nil
	}
	for _, h := range hits {
		say("  " + sBold.Render(h.Target.Label) + "  " + Pill(fmt.Sprintf("%d hit", h.Count), cAccent) + "  " + sFaint.Render(h.Target.Owner))
		for _, sn := range h.Snippets {
			say("    " + sMuted.Render("│ "+truncate(sn, min(TermWidth()-10, 74))))
		}
		say("")
	}
	return nil
}

// ------------------------------------------------------------------- sync

// RunSync fetches all git repositories concurrently and reports status.
func RunSync(root string) error {
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var results []workspace.FetchResult
	spin("Fetching all Epitech repositories", func() {
		results = workspace.FetchAll(mods)
	})
	say("")
	say(" " + Header("sync"))
	say(" " + Rule(min(TermWidth()-2, 64)))
	behind, ahead, errs := 0, 0, 0
	for _, r := range results {
		p := r.Project
		if r.Err != nil {
			errs++
			say("  " + sRed.Render("✗ ") + sText.Render(rel(root, p.Path)) + sFaint.Render("  fetch failed"))
			continue
		}
		if p.Git.Behind > 0 {
			behind++
			say("  " + sCyan.Render("↓ ") + sText.Render(rel(root, p.Path)) + sMuted.Render(fmt.Sprintf("  %d behind origin", p.Git.Behind)))
		}
		if p.Git.Ahead > 0 {
			ahead++
			say("  " + sAccent.Render("↑ ") + sText.Render(rel(root, p.Path)) + sMuted.Render(fmt.Sprintf("  %d unpushed", p.Git.Ahead)))
		}
	}
	if behind == 0 && ahead == 0 && errs == 0 {
		say("  " + sGreen.Render(fmt.Sprintf("✓ all %d repositories up to date with origin", len(results))))
	}
	say("")
	return nil
}

// ---------------------------------------------------------------- allowed

// RunAllowed extracts authorized/forbidden functions from a project's main
// subject PDF and optionally saves them for epitech predeliver.
func RunAllowed(root, projectQuery string, save bool) error {
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var proj *workspace.Project
	if projectQuery == "" {
		proj = projectAtCwd(mods)
	}
	if proj == nil {
		proj, err = pickProject(mods, projectQuery, "Authorized functions for which project?")
		if err != nil {
			return err
		}
	}
	subj := proj.MainSubject()
	if subj == nil {
		return fmt.Errorf("no main subject PDF filed for %s", proj.Name)
	}
	text, err := subjects.FullText(subj.Path)
	if err != nil {
		return fmt.Errorf("could not read %s (is pdftotext installed?): %w", subj.Name, err)
	}
	info := epitech.ParseAuthorized(text)
	say("")
	say(" " + Header("allowed"))
	var body strings.Builder
	body.WriteString(sFaint.Render("source   ") + sText.Render(subj.Name) + "\n")
	if info.Note != "" {
		body.WriteString(sFaint.Render("policy   ") + sText.Render(info.Note) + "\n")
	}
	if len(info.Allowed) > 0 {
		body.WriteString(sFaint.Render("allowed  ") + sGreen.Render(strings.Join(info.Allowed, ", ")) + "\n")
	}
	if len(info.Forbidden) > 0 {
		body.WriteString(sFaint.Render("banned   ") + sRed.Render(strings.Join(info.Forbidden, ", ")) + "\n")
	}
	if len(info.Allowed) == 0 && len(info.Forbidden) == 0 && info.Note == "" {
		body.WriteString(sYellow.Render("couldn't find an Authorized Functions section in this PDF"))
	}
	say(IndentBox(proj.Name, body.String(), min(max(TermWidth()-4, 48), 76), false))

	if len(info.Allowed) > 0 {
		dst := workspace.AllowedFilePath(proj.Path)
		if !save {
			say("  " + sMuted.Render("save for epitech predeliver: ") + sKey.Render("epi allowed "+proj.Name+" --save"))
		} else {
			sorted := append([]string(nil), info.Allowed...)
			sort.Strings(sorted)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, []byte(strings.Join(sorted, "\n")+"\n"), 0o644); err != nil {
				return err
			}
			say("  " + sGreen.Render("✓ saved to ") + sText.Render(tilde(dst)))
			say("  " + sMuted.Render("epitech predeliver will now use this list automatically"))
		}
	}
	say("")
	return nil
}

// AllowedResult is `epi allowed --json`: what epitech predeliver reads.
type AllowedResult struct {
	Project   string   `json:"project"`
	Path      string   `json:"path"`
	Subject   string   `json:"subject"`
	Allowed   []string `json:"allowed"`
	Forbidden []string `json:"forbidden"`
	Libraries []string `json:"libraries"` // allowed whole, other than CSFML: "math"
	Note      string   `json:"note,omitempty"`
}

// AllowedJSON writes the authorized functions of a project's main subject
// as JSON, for scripts: the project containing the current directory, or
// the one query names (a path inside it, or a name matching one project).
// It never prompts.
func AllowedJSON(root, query string, w io.Writer) error {
	mods, err := workspace.Scan(root)
	if err != nil {
		return err
	}
	var proj *workspace.Project
	switch {
	case query == "":
		proj = projectAtCwd(mods)
	case filepath.IsAbs(query):
		proj = projectAt(mods, query)
	default:
		if hits := workspace.FindProjects(mods, query); len(hits) == 1 {
			proj = hits[0]
		}
	}
	if proj == nil {
		if query == "" {
			return errors.New("not inside a project epi knows")
		}
		return fmt.Errorf("no single project matches %q", query)
	}
	subj := proj.MainSubject()
	if subj == nil {
		return fmt.Errorf("no main subject filed for %s", proj.Name)
	}
	text, err := subjects.FullText(subj.Path)
	if err != nil {
		return fmt.Errorf("could not read %s (is pdftotext installed?): %w", subj.Name, err)
	}
	info := epitech.ParseAuthorized(text)
	res := AllowedResult{Project: proj.Name, Path: proj.Path, Subject: subj.Path,
		Allowed: info.Allowed, Forbidden: info.Forbidden, Libraries: info.Libraries, Note: info.Note}
	for _, l := range []*[]string{&res.Allowed, &res.Forbidden, &res.Libraries} {
		if *l == nil {
			*l = []string{}
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

// --------------------------------------------------------------------- cd

// ResolveCd resolves a fuzzy project query (including "<project>/b" or
// "<project>/bootstrap" for the bootstrap subdirectory) to a directory path.
func ResolveCd(root, query string) (string, error) {
	mods, err := workspace.Scan(root)
	if err != nil {
		return "", err
	}
	wantBoot := false
	q := strings.TrimSpace(query)
	for _, suf := range []string{"/bootstrap", "/boot", "/b"} {
		if strings.HasSuffix(strings.ToLower(q), suf) {
			wantBoot = true
			q = q[:len(q)-len(suf)]
			break
		}
	}
	if q == "" {
		if !wantBoot {
			return root, nil
		}
		p := projectAtCwd(mods)
		if p == nil {
			return "", errors.New("not inside a project: use epi cd <project>/b")
		}
		if p.Bootstrap.HasDir {
			return p.Bootstrap.Dir, nil
		}
		return "", fmt.Errorf("%s has no bootstrap/ folder", p.Name)
	}
	// Module-level match (e.g. `epi cd pool` or `epi cd psu100`).
	for _, m := range mods {
		if strings.EqualFold(m.Dir, q) || strings.EqualFold(m.Code(), q) {
			return m.Path, nil
		}
	}
	proj, err := pickProject(mods, q, "Jump to which project?")
	if err != nil {
		return "", err
	}
	if wantBoot {
		if proj.Bootstrap.HasDir {
			return proj.Bootstrap.Dir, nil
		}
		return "", fmt.Errorf("%s has no bootstrap/ folder (create one with: epi bootstrap %s)", proj.Name, proj.Name)
	}
	return proj.Path, nil
}
