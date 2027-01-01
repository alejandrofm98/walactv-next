package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVODTranscodeWithSelectedSubtitleKeepsAbsoluteCueTiming(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is supplied by the API image")
	}
	root := t.TempDir()
	subtitlePath := filepath.Join(root, "sub.srt")
	if err := os.WriteFile(subtitlePath, []byte("1\n00:00:00,500 --> 00:00:01,500\nAntes\n\n2\n00:00:03,000 --> 00:00:05,000\nDespues\n\n3\n00:00:06,000 --> 00:00:07,500\nFinal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "fixture.mkv")
	generate := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-i", subtitlePath,
		"-t", "8", "-threads", "1",
		"-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-c:s", "srt",
		"-metadata:s:s:0", "language=spa", "-metadata:s:s:0", "title=Español",
		"-f", "matroska", "-y", fixture)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("could not create subtitle fixture: %v (%s)", err, output)
	}
	probe := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=index,codec_type", "-of", "json", fixture)
	probeOutput, err := probe.Output()
	if err != nil {
		t.Fatalf("could not probe fixture: %v", err)
	}
	var inventory ffprobeResult
	if err := json.Unmarshal(probeOutput, &inventory); err != nil {
		t.Fatal(err)
	}
	subtitleStream := -1
	for _, stream := range inventory.Streams {
		if stream.CodecType == "subtitle" {
			subtitleStream = stream.Index
			break
		}
	}
	if subtitleStream < 0 {
		t.Fatal("subtitle fixture has no subtitle stream")
	}
	fixtureBytes, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	upstream := &vodFixtureTransport{data: fixtureBytes}
	a := testAPI(&http.Client{Transport: upstream})
	a.cfg.VODTempDir = t.TempDir()
	p := &playback{ID: "playback-subs", UserID: "owner", SourceID: "source-subs", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": "https://provider.example/vod/secret/movie.mkv"}, ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{})}
	a.private.playbacks[p.ID] = p
	a.private.vodSlots <- struct{}{}
	job, err := a.newVODJob(context.Background(), p, 2)
	if err != nil {
		<-a.private.vodSlots
		t.Fatal(err)
	}
	job.stopParent = context.AfterFunc(p.Ctx, job.cancel)
	job.subtitleStream = subtitleStream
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
	select {
	case <-job.started:
	case <-job.done:
		t.Fatal("FFmpeg exited before its first HLS segment")
	case <-time.After(12 * time.Second):
		t.Fatal("timed out waiting for first HLS segment")
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		job.cueMu.Lock()
		cueCount := len(job.cues)
		job.cueMu.Unlock()
		if cueCount >= 2 || time.Now().After(deadline) {
			if cueCount == 0 {
				t.Fatalf("no subtitle cues were extracted with the selected subtitle stream")
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	request := sessionRequest(http.MethodGet, "/api/v1/playbacks/"+p.ID+"/transcode/"+job.generation+"/subtitles.vtt?at=2", "owner", nil)
	request.SetPathValue("id", p.ID)
	request.SetPathValue("generation", job.generation)
	response := httptest.NewRecorder()
	a.serveVODSubtitles(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("subtitle endpoint returned %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, "Despues") || !strings.Contains(body, "Final") {
		t.Fatalf("subtitle output is missing expected cues: %s", body)
	}
	if strings.Contains(body, "Antes") {
		t.Fatalf("subtitle output included a cue that ended before the transcode offset: %s", body)
	}
	if !strings.Contains(body, "00:00:03.000 --> 00:00:05.000") {
		t.Fatalf("subtitle cue timing was not kept on the absolute movie timeline: %s", body)
	}
}

type parallelVODInputTransport struct {
	firstEntered chan struct{}
	releaseFirst chan struct{}
	cancelled    chan struct{}
}

func (t *parallelVODInputTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Range") == "bytes=0-" {
		close(t.firstEntered)
		<-r.Context().Done()
		close(t.cancelled)
		<-t.releaseFirst
		return nil, r.Context().Err()
	}
	return &http.Response{
		StatusCode: http.StatusPartialContent,
		Header: http.Header{
			"Content-Type":   []string{"video/x-matroska"},
			"Content-Range":  []string{"bytes 0-3/100"},
			"Content-Length": []string{"4"},
			"Accept-Ranges":  []string{"bytes"},
		},
		ContentLength: 4,
		Body:          io.NopCloser(strings.NewReader("data")),
		Request:       r,
	}, nil
}

func TestVODInputDrainsPreviousRangeBeforeSeek(t *testing.T) {
	transport := &parallelVODInputTransport{firstEntered: make(chan struct{}), releaseFirst: make(chan struct{}), cancelled: make(chan struct{})}
	a := testAPI(&http.Client{Transport: transport})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &playback{ID: "playback-input", UserID: "owner", SourceID: "source", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": "https://provider.example/movie.mkv"}, ExpiresAt: time.Now().Add(time.Hour), Ctx: ctx, Done: make(chan struct{})}
	job := &vodJob{generation: "generation", ctx: ctx, cancel: cancel}
	p.VOD = job
	a.private.playbacks[p.ID] = p
	serve := func(rangeHeader string) (*httptest.ResponseRecorder, chan struct{}) {
		request := httptest.NewRequest(http.MethodGet, "/input", nil)
		request.Header.Set("Range", rangeHeader)
		response := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			a.serveVODInput(response, request, p, job, "/input")
		}()
		return response, done
	}
	_, firstDone := serve("bytes=0-")
	select {
	case <-transport.firstEntered:
	case <-time.After(time.Second):
		t.Fatal("first VOD range request did not reach the upstream")
	}
	second, secondDone := serve("bytes=90-")
	select {
	case <-transport.cancelled:
	case <-time.After(time.Second):
		close(transport.releaseFirst)
		t.Fatal("seek did not cancel the previous range")
	}
	third, thirdDone := serve("bytes=95-")
	select {
	case <-thirdDone:
		if third.Code != http.StatusServiceUnavailable {
			close(transport.releaseFirst)
			t.Fatal("gateway queued an additional range while draining")
		}
	case <-secondDone:
		close(transport.releaseFirst)
		t.Fatal("seek completed before the previous range drained")
	case <-time.After(time.Second):
		close(transport.releaseFirst)
		t.Fatal("gateway did not bound the waiting queue")
	}
	close(transport.releaseFirst)
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("first VOD range request did not finish")
	}
	select {
	case <-secondDone:
		if second.Code != http.StatusPartialContent || second.Body.String() != "data" {
			t.Fatalf("seek returned status %d with body %q", second.Code, second.Body.String())
		}
	case <-time.After(time.Second):
		t.Fatal("seek did not resume after draining")
	}
}

func TestVODTranscodeProbesDurationWhenClientOmitsHint(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is supplied by the API image")
	}
	root := t.TempDir()
	fixture := filepath.Join(root, "fixture.mp4")
	generate := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "3", "-threads", "1",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", "-y", fixture)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("could not create duration fixture: %v (%s)", err, output)
	}
	fixtureBytes, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	upstream := &vodFixtureTransport{data: fixtureBytes}
	a := testAPI(&http.Client{Transport: upstream})
	a.cfg.VODTempDir = t.TempDir()
	a.cfg.VODTranscodingEnabled = true
	p := &playback{ID: "playback-duration", UserID: "owner", SourceID: "source-duration", Fingerprint: "account", Format: "file", RootAsset: "root", Assets: map[string]string{"root": "https://provider.example/vod/secret/movie.mp4"}, ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{})}
	a.private.playbacks[p.ID] = p
	request := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/transcode", "owner", strings.NewReader(`{"offsetSeconds":0}`))
	request.SetPathValue("id", p.ID)
	response := httptest.NewRecorder()
	a.startVODTranscode(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("transcode without duration hint returned %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		DurationSeconds float64 `json:"durationSeconds"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.DurationSeconds < 2.5 || body.DurationSeconds > 4.5 {
		t.Fatalf("transcode did not probe the real duration: %f (%s)", body.DurationSeconds, response.Body.String())
	}
	cancel := sessionRequest(http.MethodDelete, "/api/v1/playbacks/"+p.ID+"/transcode", "owner", nil)
	cancel.SetPathValue("id", p.ID)
	cancelResponse := httptest.NewRecorder()
	a.cancelVODTranscode(cancelResponse, cancel)
	if cancelResponse.Code != http.StatusNoContent {
		t.Fatalf("cancel returned %d: %s", cancelResponse.Code, cancelResponse.Body.String())
	}
}

func TestRequestMediaWithRetryRecoversOneTransientTransportOr5xxFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		first  func(*http.Request) (*http.Response, error)
		status int
	}{
		{
			name: "transport reset",
			first: func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection reset by peer")
			},
			status: http.StatusOK,
		},
		{
			name: "upstream 502",
			first: func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("bad gateway")), Request: r}, nil
			},
			status: http.StatusOK,
		},
		{
			name: "persistent failure is bounded",
			first: func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("bad gateway")), Request: r}, nil
			},
			status: http.StatusBadGateway,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				attempts++
				if attempts == 1 || tc.status != http.StatusOK && attempts == 2 {
					return tc.first(r)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("ok")), Request: r}, nil
			})}
			req, _ := http.NewRequest(http.MethodGet, "https://provider.example/segment.ts", nil)
			resp, err := requestMediaWithRetry(client, req)
			if err != nil {
				t.Fatalf("retry failed: %v", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if attempts != 2 || resp.StatusCode != tc.status || tc.status == http.StatusOK && string(body) != "ok" {
				t.Fatalf("unexpected retry result: attempts=%d status=%d body=%q", attempts, resp.StatusCode, body)
			}
		})
	}
}

func TestProbeFrameRateParsesFractionAndBounds(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want float64
	}{
		{"30000/1001", 29.97002997},
		{"25/1", 25},
		{"60", 60},
		{"0/1001", 0},
		{"abc", 0},
		{"999/1", 0},
	} {
		got := probeFrameRate(tc.raw)
		if math.Abs(got-tc.want) > 0.0001 {
			t.Errorf("probeFrameRate(%q)=%v want %v", tc.raw, got, tc.want)
		}
	}
	view := tracksView(&vodTrackInventory{revision: "r", video: &vodVideoInfo{Codec: "h264", Width: 1920, Height: 1080, FrameRate: 25}})
	if view.Video == nil || view.Video.Codec != "h264" || view.Video.Width != 1920 || view.Video.Height != 1080 || view.Video.FrameRate != 25 {
		t.Fatalf("video probe metadata was not exposed: %#v", view)
	}
}
