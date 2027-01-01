package api

import (
	"context"
	"net/http"
	"net/http/httptest"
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

func TestVODTranscodeExtractsReferenceSubtitleWithoutSelectedSubtitle(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is supplied by the API image")
	}
	root := t.TempDir()
	srt := filepath.Join(root, "ref.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:00,400 --> 00:00:01,600\nReferencia\n"), 0o600); err != nil {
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
		"-metadata:s:s:0", "language=spa",
		"-f", "matroska", "-y", fixture)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("could not create reference fixture: %v (%s)", err, output)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	a := testAPI(&http.Client{Transport: &vodFixtureTransport{data: data}})
	a.cfg.VODTempDir = t.TempDir()
	p := &playback{ID: "playback-reference", UserID: "owner", SourceID: "source", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": "https://provider.example/vod/secret/movie.mkv"}, ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{})}
	a.private.playbacks[p.ID] = p
	a.private.vodSlots <- struct{}{}
	job, err := a.newVODJob(context.Background(), p, 0)
	if err != nil {
		<-a.private.vodSlots
		t.Fatal(err)
	}
	job.stopParent = context.AfterFunc(p.Ctx, job.cancel)
	job.subtitleStream = -1
	job.referenceStream = 2
	a.private.mu.Lock()
	p.VOD = job
	p.Active++
	a.private.mu.Unlock()
	if err := a.startVODProcess(p, job); err != nil {
		t.Fatal("start FFmpeg fixture:", err)
	}
	defer func() {
		job.stop()
		select {
		case <-job.done:
		case <-time.After(4 * time.Second):
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		job.cueMu.Lock()
		count := len(job.referenceCues)
		job.cueMu.Unlock()
		if count > 0 || time.Now().After(deadline) {
			if count == 0 {
				t.Fatal("reference subtitle cues were not extracted without a selected subtitle")
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	request := sessionRequest(http.MethodGet, "/api/v1/playbacks/"+p.ID+"/transcode/"+job.generation+"/reference-subtitles.vtt", "owner", nil)
	request.SetPathValue("id", p.ID)
	request.SetPathValue("generation", job.generation)
	response := httptest.NewRecorder()
	a.serveVODReferenceSubtitles(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Referencia") || !strings.Contains(response.Body.String(), "00:00:00.400 --> 00:00:01.600") {
		t.Fatalf("unexpected reference subtitle response: %d %s", response.Code, response.Body.String())
	}
}

func TestVODFFmpegArgsKeepSeparateSubtitleAndReferencePipes(t *testing.T) {
	args := buildVODFFmpegArgsWithStreams("http://127.0.0.1:1234/input", "/tmp/job", "mkv", 0, 1, 2, 3)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-map 0:2?") || !strings.Contains(joined, "pipe:3") || !strings.Contains(joined, "-map 0:3?") || !strings.Contains(joined, "pipe:4") {
		t.Fatalf("subtitle and reference outputs were not mapped to separate pipes: %s", joined)
	}
}
