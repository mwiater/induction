package challenges

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)
import "gopkg.in/yaml.v3"

type Replay struct {
	TrialID string
	Frames  []RoundRecord
}

func LoadReplay(path string) (Replay, error) {
	f, err := os.Open(path)
	if err != nil {
		return Replay{}, err
	}
	defer f.Close()
	r := Replay{}
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 4096), 8<<20)
	for scan.Scan() {
		var frame RoundRecord
		if err := json.Unmarshal(scan.Bytes(), &frame); err != nil {
			return Replay{}, fmt.Errorf("replay corruption: %w", err)
		}
		if r.TrialID == "" {
			r.TrialID = frame.TrialID
		}
		if frame.TrialID != r.TrialID {
			return Replay{}, fmt.Errorf("replay contains multiple trials")
		}
		r.Frames = append(r.Frames, frame)
	}
	return r, scan.Err()
}
func (r Replay) StateAt(round int) (State, error) {
	if round < 0 || round >= len(r.Frames) {
		return State{}, fmt.Errorf("replay round %d outside 0..%d", round, len(r.Frames)-1)
	}
	return r.Frames[round].Post.Clone(), nil
}
func CacheKey(c *Config, model, fingerprint, settings string, seed int64, repeat int) string {
	b, _ := yaml.Marshal(c)
	h := sha256.New()
	h.Write(b)
	fmt.Fprintf(h, "|%s|%s|%s|%d|%d|schema=1", model, fingerprint, settings, seed, repeat)
	return hex.EncodeToString(h.Sum(nil))
}
func SafeArtifactPath(root, model string, seed int64) string {
	return filepath.Join(root, "trials", safeKey(model), fmt.Sprint(seed))
}
