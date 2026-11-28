package backup

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"smail/internal/config"
	"smail/internal/localfile"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

const stateKey = "backups.v1"
const markerName = ".smail-restore-pending"
const stageDB = "smail.sqlite"
const stageKey = "secret.key"

var fileName = regexp.MustCompile(`^smail-(manual|scheduled|pre-restore)-[0-9]{8}T[0-9]{15}Z\.smailbak$`)
var stageName = regexp.MustCompile(`^\.smail-restore-[0-9]{1,20}$`)
var scheduleTime = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

type Repository interface {
	store.SettingsRepository
	Snapshot(context.Context, string) error
}
type Schedule struct {
	Enabled  bool   `json:"enabled"`
	Interval string `json:"interval"`
	Time     string `json:"time"`
	Keep     int    `json:"keep"`
}
type Info struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	Source    string    `json:"source"`
}
type Settings struct {
	PassphraseSet bool     `json:"passphraseSet"`
	Schedule      Schedule `json:"schedule"`
	LastBackup    *Info    `json:"lastBackup,omitempty"`
	LastError     string   `json:"lastError,omitempty"`
}
type record struct {
	Settings
	Recipient *Recipient `json:"recipient,omitempty"`
	LastSlot  string     `json:"lastSlot,omitempty"`
}
type Service struct {
	repo    Repository
	cfg     config.Config
	version string
	mu      sync.Mutex
	now     func() time.Time
}

func New(repo Repository, cfg config.Config, version string) (*Service, error) {
	path := filepath.Join(cfg.DataDir, "backups")
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, errors.New("无法初始化备份目录")
	}
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("备份目录必须是权限为 0700 的目录")
	}
	return &Service{repo: repo, cfg: cfg, version: version, now: time.Now}, nil
}
func (s *Service) MaxBytes() int64 { return s.cfg.BackupUploadBytes }
func (s *Service) read(ctx context.Context) (record, error) {
	v := record{Settings: Settings{Schedule: Schedule{Interval: "daily", Time: "03:00", Keep: 7}}}
	raw, err := s.repo.Setting(ctx, stateKey)
	if errors.Is(err, store.ErrNotFound) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(raw, &v)
	v.PassphraseSet = v.Recipient != nil
	return v, err
}
func (s *Service) save(ctx context.Context, r record) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.repo.SetSetting(ctx, stateKey, raw)
}
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	r, err := s.read(ctx)
	return r.Settings, err
}
func (s *Service) Update(ctx context.Context, schedule *Schedule, phrase *string) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read(ctx)
	if err != nil {
		return r.Settings, err
	}
	if schedule != nil {
		if !scheduleTime.MatchString(schedule.Time) || schedule.Interval != "daily" && schedule.Interval != "weekly" || schedule.Keep < 1 || schedule.Keep > 365 {
			return r.Settings, ErrInvalid
		}
		r.Schedule = *schedule
	}
	if phrase != nil {
		if *phrase == "" {
			r.Recipient = nil
		} else {
			p, err := recipient(*phrase)
			if err != nil {
				return r.Settings, err
			}
			r.Recipient = &p
		}
	}
	if r.Schedule.Enabled && r.Recipient == nil {
		return r.Settings, ErrPassphrase
	}
	r.PassphraseSet = r.Recipient != nil
	return r.Settings, s.save(ctx, r)
}
func (s *Service) directory() string { return filepath.Join(s.cfg.DataDir, "backups") }
func (s *Service) path(name string) (string, error) {
	if !fileName.MatchString(name) {
		return "", ErrInvalid
	}
	return filepath.Join(s.directory(), name), nil
}
func fileInfo(name string, st os.FileInfo) Info {
	stem := strings.TrimSuffix(strings.TrimPrefix(name, "smail-"), ".smailbak")
	i := strings.LastIndexByte(stem, '-')
	source, stamp := stem[:i], stem[i+1:]
	when, e := time.Parse("20060102T150405.000000000Z", stamp[:15]+"."+stamp[15:])
	if e != nil {
		when = st.ModTime().UTC()
	}
	return Info{name, st.Size(), when, source}
}
func (s *Service) List() ([]Info, error) {
	entries, err := os.ReadDir(s.directory())
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(entries))
	for _, e := range entries {
		if !e.Type().IsRegular() || !fileName.MatchString(e.Name()) {
			continue
		}
		st, err := e.Info()
		if err == nil && st.Mode().IsRegular() {
			out = append(out, fileInfo(e.Name(), st))
		}
	}
	slices.SortFunc(out, func(a, b Info) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}
func (s *Service) Open(name string) (*os.File, Info, error) {
	path, err := s.path(name)
	if err != nil {
		return nil, Info{}, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, Info{}, err
	}
	if !st.Mode().IsRegular() {
		return nil, Info{}, ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, Info{}, err
	}
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		f.Close()
		return nil, Info{}, ErrInvalid
	}
	return f, fileInfo(name, opened), nil
}
func (s *Service) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (s *Service) create(ctx context.Context, r Recipient, source string) (Info, error) {
	dir, err := os.MkdirTemp(s.cfg.DataDir, ".smail-snapshot-")
	if err != nil {
		return Info{}, err
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, stageDB)
	if err = s.repo.Snapshot(ctx, snapshot); err != nil {
		return Info{}, err
	}
	schema, err := sqlite.CleanSnapshot(ctx, snapshot, 0)
	if err != nil {
		return Info{}, err
	}
	db, err := os.Open(snapshot)
	if err != nil {
		return Info{}, err
	}
	defer db.Close()
	now := s.now().UTC()
	stamp := strings.ReplaceAll(now.Format("20060102T150405.000000000Z"), ".", "")
	name := fmt.Sprintf("smail-%s-%s.smailbak", source, stamp)
	path, err := s.path(name)
	if err != nil {
		return Info{}, err
	}
	f, err := os.CreateTemp(s.directory(), ".partial-")
	if err != nil {
		return Info{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = encrypt(ctx, f, r, Metadata{s.version, schema, now, s.cfg.SecretKey}, db); err != nil {
		return Info{}, err
	}
	if err = f.Sync(); err != nil {
		return Info{}, err
	}
	st, err := f.Stat()
	if err != nil {
		return Info{}, err
	}
	if err = f.Close(); err != nil {
		return Info{}, err
	}
	if err = os.Link(f.Name(), path); err != nil {
		return Info{}, err
	}
	if err = localfile.SyncDir(s.directory()); err != nil {
		return Info{}, err
	}
	return Info{name, st.Size(), now, source}, nil
}
func (s *Service) Manual(ctx context.Context) (Info, error) {
	if !s.mu.TryLock() {
		return Info{}, ErrPending
	}
	defer s.mu.Unlock()
	if _, err := os.Lstat(filepath.Join(s.cfg.DataDir, markerName)); err == nil {
		return Info{}, ErrPending
	}
	r, err := s.read(ctx)
	if err != nil {
		return Info{}, err
	}
	if r.Recipient == nil {
		return Info{}, ErrPassphrase
	}
	out, err := s.create(ctx, *r.Recipient, "manual")
	s.recordResult(ctx, r, out, err)
	return out, err
}
func (s *Service) recordResult(ctx context.Context, r record, v Info, err error) {
	r.LastError = ""
	if err == nil {
		r.LastBackup = &v
	} else {
		r.LastError = "生成备份失败，请检查磁盘空间与数据目录权限"
	}
	_ = s.save(ctx, r)
}
func (s *Service) scheduled(ctx context.Context) {
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()
	if _, err := os.Lstat(filepath.Join(s.cfg.DataDir, markerName)); err == nil {
		return
	}
	r, err := s.read(ctx)
	if err != nil || !r.Schedule.Enabled || r.Recipient == nil {
		return
	}
	now := s.now().UTC()
	if now.Format("15:04") < r.Schedule.Time || r.Schedule.Interval == "weekly" && now.Weekday() != time.Monday {
		return
	}
	slot := now.Format(time.DateOnly)
	if r.LastSlot == slot {
		return
	}
	r.LastSlot = slot
	if err = s.save(ctx, r); err != nil {
		return
	}
	v, err := s.create(ctx, *r.Recipient, "scheduled")
	if err == nil {
		if e := s.rotate(r.Schedule.Keep); e != nil {
			r.LastBackup = &v
			r.LastError = "定时备份已生成，但无法删除过期备份"
			_ = s.save(ctx, r)
			return
		}
	}
	s.recordResult(ctx, r, v, err)
}
func (s *Service) rotate(keep int) error {
	items, err := s.List()
	if err != nil {
		return err
	}
	for _, v := range items {
		if v.Source != "scheduled" {
			continue
		}
		keep--
		if keep >= 0 {
			continue
		}
		if err = os.Remove(filepath.Join(s.directory(), v.Name)); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		s.scheduled(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Restore 先验证整份上传，并生成当前数据的加密保护备份。成功只发布恢复日志，不触碰运行中的库。
func (s *Service) Restore(ctx context.Context, src io.Reader, phrase string, revalidate ...func() error) (Info, error) {
	if !s.mu.TryLock() {
		return Info{}, ErrPending
	}
	defer s.mu.Unlock()
	marker := filepath.Join(s.cfg.DataDir, markerName)
	if _, err := os.Lstat(marker); err == nil {
		return Info{}, ErrPending
	} else if !errors.Is(err, os.ErrNotExist) {
		return Info{}, err
	}
	dir, err := os.MkdirTemp(s.cfg.DataDir, ".smail-restore-")
	if err != nil {
		return Info{}, err
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, stageDB)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	meta, err := decrypt(ctx, src, phrase, f, s.cfg.BackupUploadBytes)
	if err != nil {
		return Info{}, err
	}
	if err = f.Sync(); err != nil {
		return Info{}, err
	}
	if err = f.Close(); err != nil {
		return Info{}, err
	}
	if meta.Schema > sqlite.SchemaVersion() {
		return Info{}, sqlite.ErrFutureSnapshot
	}
	if s.cfg.SecretFromEnv && subtle.ConstantTimeCompare(s.cfg.SecretKey[:], meta.Key[:]) != 1 {
		return Info{}, ErrRestoreKey
	}
	if _, err = sqlite.CleanSnapshot(ctx, path, meta.Schema); err != nil {
		return Info{}, err
	}
	if len(revalidate) == 1 {
		if err = revalidate[0](); err != nil {
			return Info{}, err
		}
	}
	r, err := s.read(ctx)
	if err != nil {
		return Info{}, err
	}
	// 保护备份采用本实例配置的口令；未设置时采用刚验证成功的上传口令。
	recovery := r.Recipient
	if recovery == nil {
		fallback, e := recipient(phrase)
		if e != nil {
			return Info{}, e
		}
		recovery = &fallback
	}
	old, err := s.create(ctx, *recovery, "pre-restore")
	if err != nil {
		return Info{}, err
	}
	if err = localfile.Publish(filepath.Join(dir, stageKey), bytes.NewBufferString(hex.EncodeToString(meta.Key[:])+"\n"), true); err != nil {
		return Info{}, err
	}
	if err = localfile.Publish(marker, strings.NewReader(filepath.Base(dir)+"\n"), true); err != nil {
		// 即使目录同步报错，只要标记已存在，就不能删除它指向的文件。
		if _, e := os.Lstat(marker); e == nil {
			done = true
		}
		return Info{}, err
	}
	done = true
	return old, nil
}

func ApplyPending(cfg config.Config) (bool, error) {
	file := filepath.Join(cfg.DataDir, markerName)
	raw, err := localfile.Read(file, 128)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, errors.New("无法读取待恢复标记")
	}
	name := strings.TrimSpace(string(raw))
	if !stageName.MatchString(name) {
		return false, errors.New("待恢复标记无效")
	}
	dir := filepath.Join(cfg.DataDir, name)
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return false, errors.New("待恢复目录不存在")
	}
	keyRaw, err := localfile.Read(filepath.Join(dir, stageKey), 128)
	if err != nil {
		return false, errors.New("无法读取待恢复密钥")
	}
	key, err := config.DecodeKey(strings.TrimSpace(string(keyRaw)))
	if err != nil {
		return false, errors.New("待恢复密钥格式无效")
	}
	if cfg.SecretFromEnv && subtle.ConstantTimeCompare(cfg.SecretKey[:], key[:]) != 1 {
		return false, ErrRestoreKey
	}
	source := filepath.Join(dir, stageDB)
	if _, err = sqlite.CleanSnapshot(context.Background(), source, 0); err != nil {
		return false, err
	}
	db, err := os.Open(source)
	if err != nil {
		return false, errors.New("待恢复数据库不存在")
	}
	defer db.Close()
	// 此处还未打开主库，也不接受 HTTP；标记保留直到数据库与密钥都安全落盘，可在中断后重放。
	for _, suffix := range []string{"-shm", "-wal"} {
		if err = os.Remove(cfg.DBDSN + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, errors.New("无法清理已停止数据库的日志文件")
		}
	}
	if err = localfile.Publish(cfg.DBDSN, db, false); err != nil {
		return false, errors.New("无法替换待恢复数据库")
	}
	if err = localfile.Publish(filepath.Join(cfg.DataDir, config.SecretFilename), bytes.NewReader(keyRaw), false); err != nil {
		return false, errors.New("无法替换待恢复密钥")
	}
	// 实例键或邮件编号可能已经变更，不沿用旧缓存或未完成的上传。
	for _, child := range []string{"attachments", "uploads"} {
		if err = os.RemoveAll(filepath.Join(cfg.DataDir, child)); err != nil {
			return false, errors.New("无法清理恢复前的临时缓存")
		}
	}
	if err = os.Remove(file); err != nil {
		return false, errors.New("无法完成恢复标记清理")
	}
	if err = localfile.SyncDir(cfg.DataDir); err != nil {
		return false, errors.New("无法同步恢复状态")
	}
	_ = os.RemoveAll(dir)
	return true, nil
}
