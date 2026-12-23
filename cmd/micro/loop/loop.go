// Package loop implements the 'micro loop' command, which scaffolds and
// verifies an autonomous improvement loop for a repository.
//
// The default loop assigns a maintainer-selected issue to Copilot. An optional
// mention adapter can scaffold additional roles:
//
//	planner    keeps a ranked queue in .github/loop/PRIORITIES.md
//	builder    builds a scoped issue as a single-concern PR
//	triage     turns CI failures into scoped fix issues back into the queue
//	coherence  keeps README/docs/CHANGELOG aligned with the North Star (opt-in)
//	release    cuts the next patch tag when the branch has new commits (opt-in)
//
// The workflows are the MECHANISM; each dispatch role's instruction lives in an
// editable .github/loop/prompts/<role>.md file — the POLICY. That split is what
// lets any repo (including go-micro itself) customize behavior by editing prompt
// files rather than forking the CLI. `micro loop init` writes it all; `micro
// loop verify` checks the wiring.
package loop

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"

	"github.com/urfave/cli/v2"
	"go-micro.dev/v6/cmd"
)

//go:embed templates/*
var templatesFS embed.FS

// config is the substitution surface for the templates — the whole config-vs-core
// boundary. The workflows and prompts are the reusable core; these are what a
// given repo tunes.
type config struct {
	// Shared.
	DefaultBranch   string // base branch for the loop's PRs (e.g. main)
	Dispatch        string // copilot assignment or mention
	AgentMention    string // how the workflows summon the agent (e.g. @codex)
	TokenSecret     string // repo secret holding the user PAT that drives dispatch
	CIWorkflow      string // human-readable CI workflow name(s) triage watches
	CIWorkflowsYAML string // the same as a YAML array literal, e.g. ["Lint", "Run Tests"]

	// Per-dispatch-role (set while rendering each one).
	Role         string
	WorkflowName string
	IssueTitle   string
	Group        string
	Cron         string

	// Release role.
	TagPrefix   string // tag prefix to match/bump, e.g. "v"
	ReleaseCron string
}

// dispatchRole is a cron-driven role rendered from templates/dispatch.yml.tmpl.
type dispatchRole struct {
	workflowName string
	issueTitle   string
	group        string
	cronFlag     string
	defaultCron  string
}

var dispatchRoles = map[string]dispatchRole{
	"planner":   {"Loop: Planner", "Loop: planning review", "loop-planner", "planner-cron", "0 * * * *"},
	"builder":   {"Loop: Builder", "Loop: build increment", "loop-builder", "builder-cron", "30 * * * *"},
	"coherence": {"Loop: Coherence", "Loop: coherence review", "loop-coherence", "coherence-cron", "0 7 * * *"},
	"security":  {"Loop: Security", "Loop: security review", "loop-security", "security-cron", "0 6 * * 1"},
}

// allRoles is the full set, in a stable order, for --roles=all and help text.
var allRoles = []string{"planner", "builder", "triage", "coherence", "security", "release"}

const (
	promptDir = ".github/loop/prompts"
	loopDir   = ".github/loop"
	wfDir     = ".github/workflows"
)

func init() {
	cmd.Register(&cli.Command{
		Name:  "loop",
		Usage: "Scaffold an autonomous improvement loop for a repository",
		Description: `Set up a GitHub Actions workflow to assign a scoped issue to Copilot.
Maintainers control the queue and review PRs; CI remains the correctness gate.

The optional mention adapter supports roles (choose with --roles):
  planner    keeps a ranked queue in .github/loop/PRIORITIES.md
  builder    builds the top open item as a single-concern PR
  triage     turns CI failures into scoped fix issues back into the queue
  coherence  keeps README/docs/CHANGELOG aligned with the North Star
  security   audits for vulnerabilities and files them (fixes stay human-reviewed)
  release    cuts the next patch tag when the branch has new commits

Mention roles use editable instructions in .github/loop/prompts/. Copilot
receives the selected issue's title and body as its task.

Examples:
  # Scaffold the manual Copilot assignment workflow
  micro loop init

  # Optional mention-based adapter
  micro loop init --dispatch mention --agent @agent --roles planner,builder,triage

  # Check that a repo is wired correctly
  micro loop verify`,
		Subcommands: []*cli.Command{
			{
				Name:  "init",
				Usage: "Scaffold the loop workflows, prompts, and queue into a repo",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "dir", Usage: "Target repo directory", Value: "."},
					&cli.StringFlag{Name: "roles", Usage: "Comma-separated roles, or 'all' (mention adapter only)", Value: "builder"},
					&cli.StringFlag{Name: "branch", Usage: "Base branch for the loop's PRs (auto-detected if empty)"},
					&cli.StringFlag{Name: "dispatch", Usage: "Dispatch adapter: copilot or mention", Value: "copilot"},
					&cli.StringFlag{Name: "agent", Usage: "Agent @mention (required for the mention adapter)"},
					&cli.StringFlag{Name: "token-secret", Usage: "Repo secret holding the user PAT that drives dispatch", Value: "LOOP_TOKEN"},
					&cli.StringFlag{Name: "ci-workflow", Usage: "CI workflow name(s) triage watches for failures (comma-separated)", Value: "CI"},
					&cli.StringFlag{Name: "planner-cron", Usage: "Cron schedule for the planner", Value: "0 * * * *"},
					&cli.StringFlag{Name: "builder-cron", Usage: "Cron schedule for the builder", Value: "30 * * * *"},
					&cli.StringFlag{Name: "coherence-cron", Usage: "Cron schedule for the coherence role", Value: "0 7 * * *"},
					&cli.StringFlag{Name: "security-cron", Usage: "Cron schedule for the security role", Value: "0 6 * * 1"},
					&cli.StringFlag{Name: "release-cron", Usage: "Cron schedule for the release role", Value: "0 23 * * *"},
					&cli.StringFlag{Name: "tag-prefix", Usage: "Tag prefix the release role matches and bumps", Value: "v"},
					&cli.BoolFlag{Name: "force", Usage: "Overwrite existing loop files"},
				},
				Action: runInit,
			},
			{
				Name:   "verify",
				Usage:  "Verify a repo is wired for the loop",
				Flags:  []cli.Flag{&cli.StringFlag{Name: "dir", Usage: "Target repo directory", Value: "."}},
				Action: runVerify,
			},
		},
	})
}

func runInit(c *cli.Context) error {
	dir := c.String("dir")
	roles, err := parseRoles(c.String("roles"))
	if err != nil {
		return err
	}

	ciNames := splitCSV(c.String("ci-workflow"))
	cfg := config{
		DefaultBranch:   c.String("branch"),
		Dispatch:        c.String("dispatch"),
		AgentMention:    strings.TrimSpace(c.String("agent")),
		TokenSecret:     strings.TrimSpace(c.String("token-secret")),
		CIWorkflow:      strings.Join(ciNames, ", "),
		CIWorkflowsYAML: yamlStringArray(ciNames),
		TagPrefix:       c.String("tag-prefix"),
		ReleaseCron:     c.String("release-cron"),
	}
	if cfg.Dispatch != "copilot" && cfg.Dispatch != "mention" {
		return fmt.Errorf("unknown dispatch adapter %q (valid: copilot, mention)", cfg.Dispatch)
	}
	if cfg.Dispatch == "copilot" && (len(roles) != 1 || roles[0] != "builder") {
		return fmt.Errorf("copilot dispatch supports only the builder role")
	}
	if cfg.Dispatch == "copilot" && cfg.AgentMention != "" {
		return fmt.Errorf("--agent requires --dispatch mention")
	}
	if cfg.Dispatch == "mention" && cfg.AgentMention == "" {
		return fmt.Errorf("--agent is required for mention dispatch")
	}
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(cfg.TokenSecret) {
		return fmt.Errorf("invalid token secret name %q", cfg.TokenSecret)
	}
	if cfg.DefaultBranch == "" {
		cfg.DefaultBranch = detectDefaultBranch(dir)
	}
	if cfg.AgentMention != "" && !strings.HasPrefix(cfg.AgentMention, "@") {
		cfg.AgentMention = "@" + cfg.AgentMention
	}

	crons := map[string]string{
		"planner":   c.String("planner-cron"),
		"builder":   c.String("builder-cron"),
		"coherence": c.String("coherence-cron"),
		"security":  c.String("security-cron"),
	}

	if err := scaffold(dir, cfg, roles, crons, c.Bool("force")); err != nil {
		return err
	}
	printNextSteps(cfg, roles)
	return nil
}

// parseRoles resolves the --roles flag into a validated, stable-ordered set.
func parseRoles(spec string) ([]string, error) {
	if strings.TrimSpace(spec) == "all" {
		return append([]string(nil), allRoles...), nil
	}
	want := map[string]bool{}
	for _, r := range strings.Split(spec, ",") {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !isRole(r) {
			return nil, fmt.Errorf("unknown role %q (valid: %s, or 'all')", r, strings.Join(allRoles, ", "))
		}
		want[r] = true
	}
	if len(want) == 0 {
		return nil, fmt.Errorf("no roles selected")
	}
	var out []string
	for _, r := range allRoles { // preserve canonical order
		if want[r] {
			out = append(out, r)
		}
	}
	return out, nil
}

// splitCSV splits a comma-separated flag into trimmed, non-empty values.
func splitCSV(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		out = []string{"CI"}
	}
	return out
}

// yamlStringArray renders names as a YAML/JSON flow array, e.g. ["Lint", "Run Tests"].
// Names are known workflow display names (no embedded quotes), so a simple quote is safe.
func yamlStringArray(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("%q", n)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func isRole(r string) bool {
	for _, x := range allRoles {
		if x == r {
			return true
		}
	}
	return false
}

// scaffold renders the selected roles into dir. The split is deliberate:
//   - Workflows are the MECHANISM — regenerated, and overwritten with --force.
//   - Prompts, NORTH_STAR, and PRIORITIES are the POLICY — written once and
//     never clobbered, even with --force, so re-running init to refresh the
//     workflow mechanics can't wipe curated instructions, direction, or queue.
func scaffold(dir string, cfg config, roles []string, crons map[string]string, force bool) error {
	for _, role := range roles {
		if cfg.Dispatch == "copilot" {
			if err := renderTo(dir, "templates/copilot.yml.tmpl", filepath.Join(wfDir, "loop-builder.yml"), cfg, force); err != nil {
				return err
			}
			continue
		}
		switch role {
		case "triage":
			if err := renderTo(dir, "templates/loop-triage.yml.tmpl", filepath.Join(wfDir, "loop-triage.yml"), cfg, force); err != nil {
				return err
			}
			if err := renderKeep(dir, "templates/prompts/triage.md.tmpl", filepath.Join(promptDir, "triage.md"), cfg); err != nil {
				return err
			}
		case "release":
			if err := renderTo(dir, "templates/loop-release.yml.tmpl", filepath.Join(wfDir, "loop-release.yml"), cfg, force); err != nil {
				return err
			}
		default: // dispatch roles
			d := dispatchRoles[role]
			rc := cfg
			rc.Role = role
			rc.WorkflowName = d.workflowName
			rc.IssueTitle = d.issueTitle
			rc.Group = d.group
			rc.Cron = crons[role]
			if rc.Cron == "" {
				rc.Cron = d.defaultCron
			}
			if err := renderTo(dir, "templates/dispatch.yml.tmpl", filepath.Join(wfDir, "loop-"+role+".yml"), rc, force); err != nil {
				return err
			}
			if err := renderKeep(dir, "templates/prompts/"+role+".md.tmpl", filepath.Join(promptDir, role+".md"), cfg); err != nil {
				return err
			}
		}
	}

	// Direction + queue: policy, written once, never clobbered.
	if err := renderKeep(dir, "templates/NORTH_STAR.md", filepath.Join(loopDir, "NORTH_STAR.md"), cfg); err != nil {
		return err
	}
	return renderKeep(dir, "templates/PRIORITIES.md", filepath.Join(loopDir, "PRIORITIES.md"), cfg)
}

// renderTo renders a template with cfg and writes it to dir/dest (honoring force).
func renderTo(dir, tmplName, dest string, cfg config, force bool) error {
	rendered, err := render(tmplName, cfg)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, dest), rendered, force); err != nil {
		return err
	}
	fmt.Printf("  wrote %s\n", dest)
	return nil
}

// renderKeep writes dir/dest only if it does not already exist — used for
// policy files (prompts, North Star, queue) so re-running init never clobbers
// customizations, regardless of --force.
func renderKeep(dir, tmplName, dest string, cfg config) error {
	full := filepath.Join(dir, dest)
	if fileExists(full) {
		fmt.Printf("  kept  %s (already exists)\n", dest)
		return nil
	}
	rendered, err := render(tmplName, cfg)
	if err != nil {
		return err
	}
	if err := writeFile(full, rendered, true); err != nil {
		return err
	}
	fmt.Printf("  wrote %s\n", dest)
	return nil
}

// verifyState reports what's wrong with dir's loop setup: warnings are
// non-fatal, missing are required files that aren't present.
func verifyState(dir string) (warnings, missing []string) {
	// A loop needs direction, a queue, and at least one role workflow.
	for _, dest := range []string{filepath.Join(loopDir, "NORTH_STAR.md"), filepath.Join(loopDir, "PRIORITIES.md")} {
		if !fileExists(filepath.Join(dir, dest)) {
			missing = append(missing, dest)
		}
	}

	present := presentLoopWorkflows(dir)
	if len(present) == 0 {
		missing = append(missing, wfDir+"/loop-*.yml (no role workflows found)")
	}

	// Every dispatch/triage role workflow needs its prompt file. (release has none.)
	for _, role := range present {
		workflow, _ := os.ReadFile(filepath.Join(dir, wfDir, "loop-"+role+".yml"))
		if len(workflow) == 0 {
			workflow, _ = os.ReadFile(filepath.Join(dir, wfDir, "loop-"+role+".yaml"))
		}
		if strings.Contains(string(workflow), "gh issue comment") || strings.Contains(string(workflow), "schedule:") {
			warnings = append(warnings, "review existing loop-"+role+" workflow: it may dispatch or release on a schedule")
		}
		if role == "release" {
			continue
		}
		if strings.Contains(string(workflow), "copilot-swe-agent[bot]") {
			continue
		}
		prompt := filepath.Join(promptDir, role+".md")
		if !fileExists(filepath.Join(dir, prompt)) {
			missing = append(missing, prompt+" (prompt for the loop-"+role+" workflow)")
		}
	}

	// The loop is only as good as its gate.
	if !hasCIWorkflow(dir) {
		warnings = append(warnings, "no non-loop workflow found in "+wfDir+" — the loop needs a CI gate (build/test/lint) to merge safely")
	}
	return warnings, missing
}

// presentLoopWorkflows returns the role names for which a loop-<role>.yml exists.
func presentLoopWorkflows(dir string) []string {
	entries, err := os.ReadDir(filepath.Join(dir, wfDir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "loop-") {
			continue
		}
		role := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(name, "loop-"), ".yml"), ".yaml")
		out = append(out, role)
	}
	sort.Strings(out)
	return out
}

func runVerify(c *cli.Context) error {
	dir := c.String("dir")
	warnings, missing := verifyState(dir)

	for _, m := range missing {
		fmt.Printf("  MISSING  %s\n", m)
	}
	for _, w := range warnings {
		fmt.Printf("  WARN     %s\n", w)
	}

	if len(missing) > 0 {
		return fmt.Errorf("loop is not fully scaffolded (%d item(s) missing) — run `micro loop init`", len(missing))
	}

	fmt.Printf("  OK       loop is wired: %s\n", strings.Join(presentLoopWorkflows(dir), ", "))
	fmt.Println()
	fmt.Println("Reminders the CLI can't check:")
	fmt.Println("  • Check the user token secret, Copilot access and repository permissions on GitHub.")
	fmt.Println("  • Require CI checks and appropriate human review in branch protection.")
	fmt.Println("  • Confirm assignment starts a Copilot session and produces a linked PR.")
	fmt.Println("  • Review any existing prompts and old workflows after migration.")
	if len(warnings) > 0 {
		return fmt.Errorf("%d warning(s) — see above", len(warnings))
	}
	return nil
}

func render(tmplName string, cfg config) ([]byte, error) {
	b, err := templatesFS.ReadFile(tmplName)
	if err != nil {
		return nil, err
	}
	// Custom delimiters so GitHub Actions' own ${{ }} expressions pass through
	// untouched — only << >> placeholders are substituted.
	t, err := template.New(filepath.Base(tmplName)).Delims("<<", ">>").Option("missingkey=error").Parse(string(b))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", tmplName, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, cfg); err != nil {
		return nil, fmt.Errorf("render %s: %w", tmplName, err)
	}
	return buf.Bytes(), nil
}

func writeFile(path string, content []byte, force bool) error {
	if fileExists(path) && !force {
		return fmt.Errorf("%s already exists (use --force to overwrite)", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// hasCIWorkflow reports whether .github/workflows holds any workflow that is
// not one of the loop's own (i.e. a plausible CI gate).
func hasCIWorkflow(dir string) bool {
	entries, err := os.ReadDir(filepath.Join(dir, wfDir))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "loop-") {
			continue
		}
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			return true
		}
	}
	return false
}

// detectDefaultBranch best-effort resolves the repo's default branch, falling
// back to "main".
func detectDefaultBranch(dir string) string {
	out, err := exec.Command("git", "-C", dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD").Output()
	if err == nil {
		ref := strings.TrimSpace(string(out))
		if i := strings.LastIndex(ref, "/"); i >= 0 {
			ref = ref[i+1:]
		}
		if ref != "" {
			return ref
		}
	}
	return "main"
}

func printNextSteps(cfg config, roles []string) {
	if cfg.Dispatch == "copilot" {
		fmt.Printf(`
Loop scaffolded. Next steps:
  1. Set the %s repository secret to a user token authorized to assign Copilot.
  2. Enable Copilot coding agent and require CI and human review on %q.
  3. Add a scoped issue to .github/loop/PRIORITIES.md, then run Loop: Builder
     from Actions with its issue number. Confirm the assignment and linked PR.
  4. Run micro loop verify; review old workflows and prompts when migrating.
`, cfg.TokenSecret, cfg.DefaultBranch)
		return
	}
	fmt.Printf(`
Loop scaffolded (%s). Next steps (the CLI can't do these for you):

  1. Edit .github/loop/NORTH_STAR.md — the direction the loop aligns to.
     Seed .github/loop/PRIORITIES.md with a few real items.
     Tune the per-role instructions in .github/loop/prompts/ if you like.

  2. Add a repo secret named %s: a fine-grained user PAT (contents + pull
     requests + issues write) for an account the agent (%s) responds to.
     The workflows no-op until this secret exists.

  3. Ensure a CI workflow named %q exists and branch protection on %q
     requires its checks and appropriate human review.

  4. Commit these files, then trigger a run from the Actions tab.

Verify anytime with: micro loop verify
`, strings.Join(roles, ", "), cfg.TokenSecret, cfg.AgentMention, cfg.CIWorkflow, cfg.DefaultBranch)
}
