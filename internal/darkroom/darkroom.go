package darkroom

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Manager is the daemon's Darkroom: one a daemon.
type Manager struct {
	dir   string // StateDir/darkroom: jobs.json, trials/, thumbs/
	tools *tools
	log   func(string, ...any)
	// Resolve turns a Workspace path into the file on this machine
	Resolve func(rel string) (string, error)
	// OnDone hears a trial that finished or failed, for the push
	OnDone func(*Job)

	scope string // the prefix of this daemon's scope units

	encOnce  sync.Once
	encDone  chan struct{}
	encFound map[string][]Encoder

	thumbSem chan struct{}
	hashes   *hashes

	mu      sync.Mutex
	jobs    []*Job
	wake    chan struct{}
	running map[string]context.CancelFunc
	started bool
}

// New makes the Manager for a daemon whose state is in stateDir. Its
// queue starts with Start.
func New(stateDir string, log func(string, ...any)) *Manager {
	if log == nil {
		log = func(string, ...any) {}
	}
	sum := sha256.Sum256([]byte(stateDir))
	return &Manager{
		dir:      filepath.Join(stateDir, "darkroom"),
		tools:    &tools{dir: filepath.Join(stateDir, "ffmpeg"), log: log},
		log:      log,
		scope:    "exe-darkroom-" + hex.EncodeToString(sum[:4]) + "-",
		encDone:  make(chan struct{}),
		thumbSem: make(chan struct{}, 3),
		hashes:   &hashes{file: filepath.Join(stateDir, "darkroom", "hashes.json")},
		wake:     make(chan struct{}, 1),
		running:  map[string]context.CancelFunc{},
	}
}

// Tool says where ffmpeg stands, fetching it if it is not here yet.
func (m *Manager) Tool() Tool { return m.tools.status() }

// Retry lets a failed download start again.
func (m *Manager) Retry() { m.tools.retry() }

// Capped says whether encodes run under a memory ceiling here.
func (m *Manager) Capped() bool { return capReady() }

// Start reads the queue back and works through it. A trial that was
// running when the last daemon stopped is started again from its
// beginning.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.load()
	again := false
	for _, j := range m.jobs {
		if j.State == "running" {
			j.State, j.Progress, j.Phase = "queued", 0, ""
			again = true
		}
	}
	m.saveLocked()
	m.mu.Unlock()
	go func() {
		if again {
			stopScopes(m.scope)
		}
		m.clean()
		m.work()
	}()
}

func (m *Manager) jobsFile() string          { return filepath.Join(m.dir, "jobs.json") }
func (m *Manager) trialDir(id string) string { return filepath.Join(m.dir, "trials", id) }

func (m *Manager) load() {
	b, err := os.ReadFile(m.jobsFile())
	if err != nil {
		return
	}
	var jobs []*Job
	if json.Unmarshal(b, &jobs) == nil {
		m.jobs = jobs
	}
}

// saveLocked writes the queue; m.mu is held
func (m *Manager) saveLocked() {
	b, err := json.MarshalIndent(m.jobs, "", " ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return
	}
	tmp := m.jobsFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, m.jobsFile())
	}
}

// keepFor is how long a trial stays when nobody keeps or discards it
const keepFor = 7 * 24 * time.Hour

// clean drops trials older than a week and every folder no trial owns
func (m *Manager) clean() {
	m.mu.Lock()
	keep := m.jobs[:0]
	owned := map[string]bool{}
	for _, j := range m.jobs {
		if j.State != "queued" && j.State != "running" && time.Since(j.Created) > keepFor {
			continue
		}
		keep = append(keep, j)
		owned[j.ID] = true
	}
	m.jobs = keep
	m.saveLocked()
	m.mu.Unlock()
	if ents, err := os.ReadDir(filepath.Join(m.dir, "trials")); err == nil {
		for _, e := range ents {
			if !owned[e.Name()] {
				os.RemoveAll(filepath.Join(m.dir, "trials", e.Name()))
			}
		}
	}
	// thumbnails nobody asked for in a month
	if ents, err := os.ReadDir(filepath.Join(m.dir, "thumbs")); err == nil {
		for _, e := range ents {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 30*24*time.Hour {
				os.Remove(filepath.Join(m.dir, "thumbs", e.Name()))
			}
		}
	}
}

// Jobs is the queue, newest first.
func (m *Manager) Jobs() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, 0, len(m.jobs))
	for i := len(m.jobs) - 1; i >= 0; i-- {
		out = append(out, *m.jobs[i])
	}
	return out
}

// Job finds one by its id.
func (m *Manager) Job(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID == id {
			return *j, true
		}
	}
	return Job{}, false
}

// TrialFile is where a finished trial's file is on this machine.
func (m *Manager) TrialFile(j Job) string {
	if j.File == "" {
		return ""
	}
	return filepath.Join(m.trialDir(j.ID), j.File)
}

// ErrNoJob is a trial that is not in the queue (any more).
var ErrNoJob = errors.New("no such trial")

// Add queues a trial of the Workspace file rel. A preview of a file that
// already has one (made or on its way) is that one.
func (m *Manager) Add(rel, preset string, opt Options) (Job, error) {
	if _, ok := presets[preset]; !ok {
		return Job{}, fmt.Errorf("unknown preset %q", preset)
	}
	if KindOf(rel) != Video {
		return Job{}, errors.New("only a video can be compressed")
	}
	abs, err := m.Resolve(rel)
	if err != nil {
		return Job{}, err
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return Job{}, errors.New("no such video in the Workspace")
	}
	if err := opt.check(preset); err != nil {
		return Job{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if preset == "preview" {
		for _, j := range m.jobs {
			if j.Preset == "preview" && j.Path == rel && j.Options.Codec == opt.Codec && j.SrcSize == st.Size() &&
				j.SrcMod.Equal(st.ModTime()) && j.State != "failed" {
				return *j, nil
			}
		}
	}
	j := &Job{ID: newID(), Path: rel, Preset: preset, Options: opt, State: "queued",
		Created: time.Now().UTC(), SrcSize: st.Size(), SrcMod: st.ModTime()}
	m.jobs = append(m.jobs, j)
	// the queue holds the last fifty trials; the oldest finished ones go
	for len(m.jobs) > 50 {
		i := slicesIndex(m.jobs, func(j *Job) bool { return j.State != "queued" && j.State != "running" })
		if i < 0 {
			break
		}
		os.RemoveAll(m.trialDir(m.jobs[i].ID))
		m.jobs = append(m.jobs[:i], m.jobs[i+1:]...)
	}
	m.saveLocked()
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return *j, nil
}

func slicesIndex[T any](s []T, f func(T) bool) int {
	for i, v := range s {
		if f(v) {
			return i
		}
	}
	return -1
}

// Remove stops a trial if it runs and throws it and its file away.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	i := slicesIndex(m.jobs, func(j *Job) bool { return j.ID == id })
	if i < 0 {
		m.mu.Unlock()
		return ErrNoJob
	}
	if cancel := m.running[id]; cancel != nil {
		cancel()
	}
	m.jobs = append(m.jobs[:i], m.jobs[i+1:]...)
	m.saveLocked()
	m.mu.Unlock()
	return os.RemoveAll(m.trialDir(id))
}

// MarkKept records where a trial was saved in the Workspace.
func (m *Manager) MarkKept(id, rel string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID == id {
			j.Kept = rel
		}
	}
	m.saveLocked()
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// work runs the queue, one trial at a time, oldest first.
func (m *Manager) work() {
	for {
		m.mu.Lock()
		var j *Job
		for _, q := range m.jobs {
			if q.State == "queued" {
				j = q
				break
			}
		}
		if j == nil {
			m.mu.Unlock()
			<-m.wake
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.running[j.ID] = cancel
		j.State, j.Started, j.Progress, j.Error, j.attempt = "running", time.Now().UTC(), 0, "", j.attempt+1
		m.saveLocked()
		snap := *j
		m.mu.Unlock()

		res, err := m.run(ctx, snap, func(phase string, f float64) {
			m.mu.Lock()
			j.Phase, j.Progress = phase, f
			m.mu.Unlock()
		})
		cancel()

		m.mu.Lock()
		delete(m.running, j.ID)
		gone := slicesIndex(m.jobs, func(q *Job) bool { return q == j }) < 0
		if !gone {
			j.Finished, j.Phase = time.Now().UTC(), ""
			if err != nil {
				j.State, j.Error, j.Progress = "failed", err.Error(), 0
				m.log("darkroom: %s of %s failed: %v", j.Preset, j.Path, err)
			} else {
				j.State, j.Progress = "done", 1
				res.apply(j)
			}
			m.saveLocked()
		}
		done := *j
		m.mu.Unlock()
		if !gone && m.OnDone != nil {
			m.OnDone(&done)
		}
	}
}

// runQuiet runs ffmpeg and says only why it failed
func (m *Manager) runQuiet(ctx context.Context, name string, args []string) error {
	var stderr bytes.Buffer
	cmd := command(ctx, name, args...)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	lower(cmd)
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New(or(errLine(stderr.String()), err.Error()))
	}
	return nil
}

// sortJobs keeps the queue in the order trials were asked for
func (m *Manager) sortJobs() {
	sort.SliceStable(m.jobs, func(a, b int) bool { return m.jobs[a].Created.Before(m.jobs[b].Created) })
}
