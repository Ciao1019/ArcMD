package spacegit

import (
	"container/heap"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/merge"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// FileStatus classifies a working tree or commit file change.
type FileStatus uint8

const (
	StatusModified FileStatus = iota
	StatusAdded
	StatusDeleted
	StatusUntracked
	StatusConflicted
)

func (s FileStatus) String() string {
	switch s {
	case StatusAdded:
		return "A"
	case StatusDeleted:
		return "D"
	case StatusUntracked:
		return "?"
	case StatusConflicted:
		return "!"
	default:
		return "M"
	}
}

// FileChange holds one changed path and its line diff counts.
type FileChange struct {
	Path    string
	Status  FileStatus
	Added   int
	Removed int
	Binary  bool
}

// ConflictSnippet is a compact single-hunk preview of conflicting lines
// between the remote commit and local working branch.
type ConflictSnippet struct {
	Line       int    `json:"line"`
	LocalLine  string `json:"localLine"`
	RemoteLine string `json:"remoteLine"`
}

// MergeConflict stores one unresolved three-way merge conflict produced by Pull.
type MergeConflict struct {
	Path         string            `json:"path"`
	Binary       bool              `json:"binary,omitempty"`
	LocalExists  bool              `json:"localExists,omitempty"`
	RemoteExists bool              `json:"remoteExists,omitempty"`
	BaseText     string            `json:"baseText,omitempty"`
	LocalText    string            `json:"localText,omitempty"`
	RemoteText   string            `json:"remoteText,omitempty"`
	Snippets     []ConflictSnippet `json:"snippets,omitempty"`
}

// PendingMerge persists an in-progress merge initiated by Pull.
type PendingMerge struct {
	LocalHash    string          `json:"localHash"`
	RemoteHash   string          `json:"remoteHash"`
	RemoteBranch string          `json:"remoteBranch"`
	RemoteAuthor string          `json:"remoteAuthor,omitempty"`
	WrittenPaths []string        `json:"writtenPaths,omitempty"`
	Conflicts    []MergeConflict `json:"conflicts"`
}

// BranchInfo describes a local branch.
type BranchInfo struct {
	Name      string
	Hash      string
	IsCurrent bool
}

// RepoSnapshot captures the current repository status for UI display.
type RepoSnapshot struct {
	IsRepo       bool
	HasHead      bool
	Detached     bool
	Branch       string
	HeadHash     string
	RemoteName   string
	RemoteURL    string
	Ahead        int
	Behind       int
	TotalAdded   int
	TotalRemoved int
	Changes      []FileChange
	PendingMerge *PendingMerge
	Branches     []BranchInfo
}

func pendingMergePath(root string) string {
	return filepath.Join(root, ".git", "arcmd-merge.json")
}

// LoadPendingMerge reads .git/arcmd-merge.json if present.
func LoadPendingMerge(root string) (*PendingMerge, error) {
	if root == "" {
		return nil, nil
	}
	unlock := lockRepo(root)
	defer unlock()
	return loadPendingMergeUnlocked(root)
}

func loadPendingMergeUnlocked(root string) (*PendingMerge, error) {
	raw, err := os.ReadFile(pendingMergePath(root))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var pm PendingMerge
	if err := json.Unmarshal(raw, &pm); err != nil {
		return nil, err
	}
	return &pm, nil
}

func savePendingMerge(root string, pm *PendingMerge) error {
	p := pendingMergePath(root)
	if pm == nil {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	out, err := json.MarshalIndent(pm, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, out, 0o600)
}

// Status scans root and returns a complete snapshot of branches, diffs,
// ahead/behind counts, and any pending merge conflicts.
func Status(root string) (RepoSnapshot, error) {
	if !IsRepo(root) {
		return RepoSnapshot{IsRepo: false}, nil
	}
	unlock := lockRepo(root)
	defer unlock()
	repo, err := openRepo(root)
	if err != nil {
		return RepoSnapshot{}, err
	}
	snap := RepoSnapshot{IsRepo: true}

	if cfg, err := repo.Config(); err == nil && cfg != nil {
		if rem, ok := cfg.Remotes["origin"]; ok && len(rem.URLs) > 0 {
			snap.RemoteName = "origin"
			snap.RemoteURL = rem.URLs[0]
		} else {
			for name, rem := range cfg.Remotes {
				if len(rem.URLs) > 0 {
					snap.RemoteName = name
					snap.RemoteURL = rem.URLs[0]
					break
				}
			}
		}
	}

	var headTree *object.Tree
	var headCommit *object.Commit
	if head, err := repo.Head(); err == nil && head != nil {
		snap.HasHead = true
		snap.HeadHash = head.Hash().String()
		if head.Name().IsBranch() {
			snap.Branch = head.Name().Short()
		} else {
			snap.Detached = true
			snap.Branch = snap.HeadHash[:min(7, len(snap.HeadHash))]
		}
		if c, err := repo.CommitObject(head.Hash()); err == nil {
			headCommit = c
			headTree, _ = c.Tree()
		}
	} else {
		snap.Branch = defaultBranch
	}

	if branches, err := listBranchesFromRepo(repo, snap.Branch, snap.Detached); err == nil {
		snap.Branches = branches
	}

	if pm, err := loadPendingMergeUnlocked(root); err == nil && pm != nil {
		snap.PendingMerge = pm
	}

	conflictSet := make(map[string]bool)
	if snap.PendingMerge != nil {
		for _, cf := range snap.PendingMerge.Conflicts {
			conflictSet[filepath.ToSlash(cf.Path)] = true
		}
	}

	wt, err := repo.Worktree()
	if err != nil {
		return snap, err
	}
	st, err := wt.Status()
	if err != nil {
		return snap, err
	}

	var changes []FileChange
	seen := make(map[string]bool)
	for rawPath, fs := range st {
		rel := filepath.ToSlash(rawPath)
		if isIgnoredPath(rel) {
			continue
		}
		if fs.Worktree == git.Unmodified && fs.Staging == git.Unmodified {
			continue
		}
		seen[rel] = true
		fc := classifyAndDiffWorking(root, headTree, rel, fs, conflictSet[rel])
		changes = append(changes, fc)
	}
	// Ensure any unresolved conflict file appears even if working tree matches HEAD.
	for rel := range conflictSet {
		if !seen[rel] && !isIgnoredPath(rel) {
			changes = append(changes, FileChange{Path: rel, Status: StatusConflicted})
		}
	}

	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Status == StatusConflicted && changes[j].Status != StatusConflicted {
			return true
		}
		if changes[i].Status != StatusConflicted && changes[j].Status == StatusConflicted {
			return false
		}
		return changes[i].Path < changes[j].Path
	})

	for _, ch := range changes {
		snap.TotalAdded += ch.Added
		snap.TotalRemoved += ch.Removed
	}
	snap.Changes = changes

	if headCommit != nil && snap.RemoteName != "" && !snap.Detached && snap.Branch != "" {
		remRefName := plumbing.NewRemoteReferenceName(snap.RemoteName, snap.Branch)
		if remRef, err := repo.Reference(remRefName, true); err == nil && remRef != nil {
			if remCommit, err := repo.CommitObject(remRef.Hash()); err == nil {
				snap.Ahead, snap.Behind = aheadBehind(repo, headCommit, remCommit)
			}
		}
	}

	return snap, nil
}

func classifyAndDiffWorking(root string, headTree *object.Tree, rel string, fs *git.FileStatus, conflicted bool) FileChange {
	fc := FileChange{Path: rel}
	switch {
	case conflicted:
		fc.Status = StatusConflicted
	case fs.Worktree == git.Untracked:
		fc.Status = StatusUntracked
	case fs.Worktree == git.Deleted || fs.Staging == git.Deleted:
		fc.Status = StatusDeleted
	case fs.Staging == git.Added:
		fc.Status = StatusAdded
	default:
		fc.Status = StatusModified
	}

	var oldBytes, newBytes []byte
	var oldOK, newOK bool
	if headTree != nil {
		oldBytes, oldOK, _ = readTreeFile(headTree, rel)
	}
	if fc.Status != StatusDeleted {
		if full, rerr := resolveRepoPath(root, rel); rerr == nil {
			if data, err := os.ReadFile(full); err == nil {
				newBytes = data
				newOK = true
			}
		}
	}
	if (oldOK && isBinaryBytes(oldBytes)) || (newOK && isBinaryBytes(newBytes)) {
		fc.Binary = true
		return fc
	}
	oldText := ""
	newText := ""
	if oldOK {
		oldText = string(oldBytes)
	}
	if newOK {
		newText = string(newBytes)
	}
	diff := merge.UnifiedDiff(oldText, newText, 0)
	fc.Added = diff.Added
	fc.Removed = diff.Removed
	return fc
}

const (
	aheadBehindLimit = 200
	aheadBehindWalk  = 4096
	abFlagLocal      = uint8(1 << 0)
	abFlagRemote     = uint8(1 << 1)
	abFlagCommon     = abFlagLocal | abFlagRemote
)

type commitMaxHeap []*object.Commit

func (h commitMaxHeap) Len() int { return len(h) }
func (h commitMaxHeap) Less(i, j int) bool {
	ti, tj := h[i].Committer.When, h[j].Committer.When
	if !ti.Equal(tj) {
		return ti.After(tj)
	}
	return string(h[i].Hash[:]) > string(h[j].Hash[:])
}
func (h commitMaxHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *commitMaxHeap) Push(x any)   { *h = append(*h, x.(*object.Commit)) }
func (h *commitMaxHeap) Pop() any {
	old := *h
	n := len(old)
	c := old[n-1]
	old[n-1] = nil
	*h = old[:n-1]
	return c
}

func aheadBehind(repo *git.Repository, local, remote *object.Commit) (ahead, behind int) {
	if local.Hash == remote.Hash {
		return 0, 0
	}
	flags := map[plumbing.Hash]uint8{
		local.Hash:  abFlagLocal,
		remote.Hash: abFlagRemote,
	}
	commits := map[plumbing.Hash]*object.Commit{
		local.Hash:  local,
		remote.Hash: remote,
	}
	inHeap := map[plumbing.Hash]bool{
		local.Hash:  true,
		remote.Hash: true,
	}
	pq := &commitMaxHeap{local, remote}
	heap.Init(pq)

	hasNonCommon := func() bool {
		for _, c := range *pq {
			if flags[c.Hash] != abFlagCommon {
				return true
			}
		}
		return false
	}

	markVisitedCommon := func(start plumbing.Hash) {
		stack := []plumbing.Hash{start}
		for len(stack) > 0 {
			h := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c, ok := commits[h]
			if !ok {
				continue
			}
			for _, ph := range c.ParentHashes {
				if pf, seen := flags[ph]; seen && pf != abFlagCommon {
					flags[ph] = abFlagCommon
					stack = append(stack, ph)
				}
			}
		}
	}

	steps := 0
	for pq.Len() > 0 && hasNonCommon() && steps < aheadBehindWalk {
		cur := heap.Pop(pq).(*object.Commit)
		delete(inHeap, cur.Hash)
		steps++
		f := flags[cur.Hash]
		for _, ph := range cur.ParentHashes {
			prev, seen := flags[ph]
			next := prev | f
			if seen && next == prev {
				continue
			}
			flags[ph] = next
			if next == abFlagCommon && seen {
				markVisitedCommon(ph)
			}
			pc, ok := commits[ph]
			if !ok {
				var err error
				pc, err = repo.CommitObject(ph)
				if err != nil {
					continue
				}
				commits[ph] = pc
			}
			if !inHeap[ph] {
				heap.Push(pq, pc)
				inHeap[ph] = true
			}
		}
	}

	for _, f := range flags {
		switch f {
		case abFlagLocal:
			if ahead < aheadBehindLimit {
				ahead++
			}
		case abFlagRemote:
			if behind < aheadBehindLimit {
				behind++
			}
		}
	}
	return ahead, behind
}

func extractConflictSnippets(baseText, localText, remoteText string, maxSnippets int) []ConflictSnippet {
	if maxSnippets <= 0 {
		maxSnippets = 4
	}
	sess := merge.NewSession(baseText, localText, remoteText)
	sess.ApplyNonConflicting()
	var out []ConflictSnippet
	for _, ch := range sess.Chunks {
		if ch.Kind != merge.ChunkConflict {
			continue
		}
		line := ch.LeftStart + 1
		localLine := strings.TrimSpace(strings.Join(ch.LeftLines, " "))
		remoteLine := strings.TrimSpace(strings.Join(ch.RightLines, " "))
		if len(ch.LeftLines) > 0 {
			localLine = ch.LeftLines[0]
		}
		if len(ch.RightLines) > 0 {
			remoteLine = ch.RightLines[0]
		}
		out = append(out, ConflictSnippet{
			Line:       line,
			LocalLine:  localLine,
			RemoteLine: remoteLine,
		})
		if len(out) >= maxSnippets {
			break
		}
	}
	return out
}
