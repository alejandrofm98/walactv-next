package api

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVODProbeReportsForcedSubtitleDisposition(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is supplied by the API image")
	}
	root := t.TempDir()
	srt := filepath.Join(root, "forced.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:01,000 --> 00:00:02,000\nForzado\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "fixture.mkv")
	generate := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-i", srt,
		"-t", "4", "-threads", "1",
		"-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-c:s", "srt",
		"-metadata:s:s:0", "language=spa", "-disposition:s:0", "forced",
		"-f", "matroska", "-y", fixture)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("could not create disposition fixture: %v (%s)", err, output)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	upstream := &vodFixtureTransport{data: data}
	a := testAPI(&http.Client{Transport: upstream})
	p := &playback{ID: "playback-probe-forced", UserID: "owner", SourceID: "source", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": "https://provider.example/vod/secret/movie.mkv"}, ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{})}
	p.VOD = &vodJob{generation: "probe"}
	a.private.playbacks[p.ID] = p
	output, err := a.runVODProbe(context.Background(), p, p.VOD)
	if err != nil {
		t.Fatal(err)
	}
	subtitleFound := false
	for _, track := range output.tracks {
		if track.Type != "subtitle" {
			continue
		}
		subtitleFound = true
		if !track.Forced || track.Language != "spa" || !track.Selectable {
			t.Fatalf("unexpected subtitle track metadata: %#v", track)
		}
	}
	if !subtitleFound {
		t.Fatal("probe did not return the embedded subtitle track")
	}
}

func TestVODFFmpegArgsResetHLSClockButKeepAbsoluteSubtitles(t *testing.T) {
	args := buildVODFFmpegArgsWithTracks("http://127.0.0.1:1234/input", "/tmp/job", "mkv", 120, 1, 2)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "setpts=PTS-STARTPTS") || !strings.Contains(joined, "asetpts=PTS-STARTPTS") {
		t.Fatalf("HLS A/V timestamps are not reset after seeking: %s", joined)
	}
	if !strings.Contains(joined, "-copyts") || !strings.Contains(joined, "pipe:3") {
		t.Fatalf("subtitle output does not retain absolute timestamps: %s", joined)
	}
}

func TestVODProbeDetectsEmbeddedSubtitlesWithoutExtensionOrWrongExtension(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is supplied by the API image")
	}
	root := t.TempDir()
	srt := filepath.Join(root, "es.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:01,000 --> 00:00:02,000\nHola\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "fixture.mkv")
	generate := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-i", srt,
		"-t", "2", "-threads", "1",
		"-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-c:s", "srt",
		"-metadata:s:s:0", "language=spa",
		"-f", "matroska", "-y", fixture)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("could not create probe fixture: %v (%s)", err, output)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, sourceURL := range []string{
		"https://provider.example/vod/secret/stream?token=secret",
		"https://provider.example/vod/secret/movie.mp4?token=secret",
	} {
		a := testAPI(&http.Client{Transport: &vodFixtureTransport{data: data}})
		p := &playback{ID: "playback-probe-detected", UserID: "owner", SourceID: "source", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": sourceURL}, ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{})}
		p.VOD = &vodJob{generation: "probe"}
		a.private.playbacks[p.ID] = p
		output, err := a.runVODProbe(context.Background(), p, p.VOD)
		if err != nil {
			t.Fatalf("probe failed for %s: %v", sourceURL, err)
		}
		found := false
		for _, track := range output.tracks {
			if track.Type == "subtitle" && track.Selectable && track.Language == "spa" {
				found = true
			}
		}
		if !found {
			t.Fatalf("probe did not detect the embedded subtitle for %s: %#v", sourceURL, output.tracks)
		}
	}
}
