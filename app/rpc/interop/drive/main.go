// Command interop drives a server built on app/rpc with the original Go client.
//
//	interop check URL FULL AGENT   behaviour, one line per check
//	interop load URL FULL CLIENTS STREAMS ROUNDS
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"glitched-nova/internal/client"
	"glitched-nova/internal/protocol"
)

var failed int

func check(name string, ok bool, detail ...any) {
	if ok {
		fmt.Println("ok   ", name)
		return
	}
	failed++
	fmt.Println("FAIL ", name, fmt.Sprint(detail...))
}

func dial(base, token string) (*client.Client, error) {
	c, err := client.New(client.Options{StaticConfig: &protocol.BootstrapConfig{
		HTTPURL: base, WSURL: "ws" + strings.TrimPrefix(base, "http") + "/ws", Token: token,
	}})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return c, c.Connect(ctx)
}

func httpDo(method, url, token, ctype string, body []byte) (int, http.Header, string) {
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func shortCtx() context.Context {
	ctx, _ := context.WithTimeout(context.Background(), 5*time.Second)
	return ctx
}

func dialStatus(url string, h http.Header) int {
	c, resp, err := websocket.Dial(shortCtx(), url, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		c.CloseNow()
		return 101
	}
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

func code(err error) string {
	var e *protocol.RPCError
	if errors.As(err, &e) {
		return string(e.Code)
	}
	return fmt.Sprint(err)
}

func checks(base, full, agent string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ws := "ws" + strings.TrimPrefix(base, "http") + "/ws"

	st, h, body := httpDo("GET", base+"/healthz", "", "", nil)
	var health protocol.HealthStatus
	check("GET /healthz", st == 200 && json.Unmarshal([]byte(body), &health) == nil && health.Ready && h.Get("Content-Type") == "application/json", st, body)
	st, _, body = httpDo("GET", base+"/nope", "", "", nil)
	check("unknown path is Go's 404", st == 404 && body == "404 page not found\n", st, body)
	st, h, _ = httpDo("DELETE", base+"/healthz", "", "", nil)
	check("wrong method is 405 with Allow", st == 405 && h.Get("Allow") == "GET, HEAD", st, h)
	st, h, body = httpDo("HEAD", base+"/healthz", "", "", nil)
	check("HEAD has a length and no body", st == 200 && body == "" && h.Get("Content-Length") != "", st, body, h)

	check("wrong bearer is 401", dialStatus(ws, http.Header{"Authorization": {"Bearer wrong"}}) == 401)
	check("foreign origin is 403", dialStatus(ws, http.Header{"Authorization": {"Bearer " + full}, "Origin": {"https://evil.example.com"}}) == 403)
	check("loopback origin is allowed", dialStatus(ws, http.Header{"Authorization": {"Bearer " + full}, "Origin": {"http://localhost:3000"}}) == 101)
	check("X-Nova-Token is accepted", dialStatus(ws, http.Header{"X-Nova-Token": {full}, "Authorization": {"Basic proxy"}}) == 101)
	check("bearer subprotocol is accepted", dialStatus(ws, http.Header{"Sec-WebSocket-Protocol": {"nova-bearer." + full}}) == 101)
	st, _, body = httpDo("GET", base+"/ws", full, "", nil)
	check("plain GET /ws is 426", st == 426, st, body)

	st, _, body = httpDo("POST", base+"/api/ws-ticket", "", "", nil)
	check("ticket without token is 401", st == 401 && body == "unauthorized\n", st, body)
	st, _, body = httpDo("POST", base+"/api/ws-ticket", full, "", nil)
	var ticket struct {
		Ticket    string    `json:"ticket"`
		Scope     string    `json:"scope"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	err := json.Unmarshal([]byte(body), &ticket)
	check("ticket is minted", st == 200 && err == nil && len(ticket.Ticket) == 64 && ticket.Scope == "full" && time.Until(ticket.ExpiresAt) > 50*time.Second, st, body, err)
	check("ticket opens a socket", dialStatus(ws+"?ticket="+ticket.Ticket, nil) == 101)
	check("ticket works once", dialStatus(ws+"?ticket="+ticket.Ticket, nil) == 401)

	st, _, body = httpDo("POST", base+"/api/pair/redeem", "", "text/plain", []byte("{}"))
	check("pairing wants JSON", st == 415, st, body)
	st, _, body = httpDo("POST", base+"/api/pair/redeem", "", "application/json; charset=utf-8", []byte(`{"code":"NOVA-GOOD-CODE"}`))
	check("pairing code redeems", st == 200 && strings.Contains(body, `"token"`), st, body)
	for _, x := range []struct {
		code string
		want int
	}{{"NOVA-USED-CODE", 409}, {"NOVA-LATE-CODE", 410}, {"NOVA-NONE-CODE", 404}} {
		st, _, body = httpDo("POST", base+"/api/pair/redeem", "", "application/json", []byte(`{"code":"`+x.code+`"}`))
		check("pairing "+x.code, st == x.want, st, body)
	}
	for i := 0; i < 8; i++ {
		st, h, _ = httpDo("POST", base+"/api/pair/redeem", "", "application/json", []byte(`{"code":"NOVA-NONE-CODE"}`))
	}
	check("pairing is rate limited", st == 429 && h.Get("Retry-After") == "60", st)

	st, _, body = httpDo("GET", base+"/api/stream/2000", full, "", nil)
	check("chunked answer arrives whole", st == 200 && strings.HasPrefix(body, "data: 0\n\n") && strings.HasSuffix(body, "data: 1999\n\n"), st, len(body))
	st, _, body = httpDo("POST", base+"/api/upload", full, "", make([]byte, 20<<20))
	check("20 MiB upload", st == 201 && strings.Contains(body, `"bytes":20971520`) && strings.Contains(body, `"peer":"127.0.0.1"`), st, body)
	req, _ := http.NewRequest("POST", base+"/api/upload", io.MultiReader(bytes.NewReader(make([]byte, 3<<20)))) // no length: chunked
	req.Header.Set("Authorization", "Bearer "+full)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		b, _ := io.ReadAll(resp.Body)
		check("chunked upload", strings.Contains(string(b), `"bytes":3145728`), string(b))
	}

	c, err := dial(base, full)
	if err != nil {
		check("connect", false, err)
		return
	}
	defer c.Close()
	info, err := c.DaemonInfo(ctx)
	check("daemon.info through the typed client", err == nil && info.HostID == "demo-host", err)
	var echo json.RawMessage
	big := map[string]string{"s": strings.Repeat("é<x>", 1_000_000)}
	err = c.Call(ctx, "test.echo", big, &echo)
	var back map[string]string
	_ = json.Unmarshal(echo, &back)
	check("5 MB echo is intact", err == nil && back["s"] == big["s"], err, len(echo))
	err = c.Call(ctx, "no.such", nil, nil)
	check("unknown method", code(err) == "not_found" && strings.Contains(err.Error(), `unknown RPC method "no.such"`), err)

	short, stop := context.WithTimeout(ctx, 30*time.Millisecond)
	t0 := time.Now()
	err = c.Call(short, "test.sleep", nil, nil)
	stop()
	check("caller cancel returns at once", errors.Is(err, context.DeadlineExceeded) && time.Since(t0) < 200*time.Millisecond, err, time.Since(t0))
	err = c.Call(ctx, "test.echo", 1, &echo)
	check("connection survives a cancel", err == nil && string(echo) == "1", err)

	var wg sync.WaitGroup
	t0 = time.Now()
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = c.Call(ctx, "test.sleep", nil, nil) }()
	}
	wg.Wait()
	check("40 sleeps of 300 ms run together", time.Since(t0) < 600*time.Millisecond, time.Since(t0))

	s, err := c.Subscribe(ctx, "subscribe.events", nil)
	check("subscribe", err == nil, err)
	var pub struct{ Streams, Dropped int }
	err = c.Call(ctx, "test.publish", map[string]any{"count": 200}, &pub)
	check("a publish right behind a subscribe reaches it", err == nil && pub.Streams == 1 && pub.Dropped == 0, err, pub)
	ordered := true
	var first int64 = -1
	for i := 0; i < 200; i++ {
		var ev struct{ Seq int64 }
		ok, err := s.NextContext(ctx, &ev)
		if !ok || err != nil {
			ordered = false
			break
		}
		if first < 0 {
			first = ev.Seq
		}
		ordered = ordered && ev.Seq == first+int64(i)
	}
	check("200 events in order", ordered)
	_ = s.Cancel()
	var subs struct{ Count int }
	for i := 0; i < 50; i++ {
		_ = c.Call(ctx, "test.subscribers", nil, &subs)
		if subs.Count == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	check("cancel unsubscribes", subs.Count == 0, subs)

	s, _ = c.Subscribe(ctx, "terminal.attach", map[string]string{"terminalId": "t1"})
	got := 0
	for {
		short, stop := context.WithTimeout(ctx, 200*time.Millisecond)
		ok, err := s.NextContext(short, nil)
		stop()
		if !ok || err != nil {
			break
		}
		got++
	}
	check("window stops after 8 unacknowledged items", got == 8, got)
	_ = s.Ack(3)
	for {
		short, stop := context.WithTimeout(ctx, 200*time.Millisecond)
		ok, err := s.NextContext(short, nil)
		stop()
		if !ok || err != nil {
			break
		}
		got++
	}
	check("3 credits bring 3 items", got == 11, got)
	ended := false
	for !ended {
		_ = s.Ack(8)
		for i := 0; i < 8; i++ {
			short, stop := context.WithTimeout(ctx, 300*time.Millisecond)
			ok, err := s.NextContext(short, nil)
			stop()
			if !ok && err == nil {
				ended = true
				break
			}
			if err != nil {
				break
			}
			got++
		}
		if ctx.Err() != nil {
			break
		}
	}
	check("the stream ends after 40 items", got == 40 && ended, got)

	tc, err := c.OpenTerminalConn(ctx, client.TerminalConnOptions{TerminalID: "t1"})
	if err == nil {
		b, err := io.ReadAll(tc)
		check("Go TerminalConn reads to the end", err == nil && len(b) == 40*6, err, len(b))
	} else {
		check("Go TerminalConn", false, err)
	}

	a, err := dial(base, agent)
	if err != nil {
		check("agent connect", false, err)
		return
	}
	_, err = a.DaemonHealth(ctx)
	check("agent may call daemon.health", err == nil, err)
	err = a.Call(ctx, "test.echo", 1, nil)
	check("agent may not call a full method", code(err) == "forbidden" && strings.Contains(err.Error(), `method "test.echo" requires full scope (current scope: agent)`), err)
	err = a.Call(ctx, "no.such", nil, nil)
	check("agent can't probe for methods", code(err) == "forbidden", err)
	_ = a.Close()

	if rc, err := c.DialPath(ctx, "/api/pool/relay"); err == nil {
		nc := websocket.NetConn(ctx, rc, websocket.MessageBinary)
		want := bytes.Repeat([]byte("relay!"), 100_000)
		go func() {
			for off := 0; off < len(want); off += 5000 {
				_, _ = nc.Write(want[off:min(off+5000, len(want))])
			}
		}()
		have := make([]byte, len(want))
		_, err := io.ReadFull(nc, have)
		check("relayed socket carries bytes both ways", err == nil && bytes.Equal(have, want), err)
		_ = rc.Write(ctx, websocket.MessageBinary, []byte("bye"))
		_, err = nc.Read(make([]byte, 1))
		check("relay closes when its handler returns", err == io.EOF, err)
	} else {
		check("dial relay", false, err)
	}
	check("relay needs a full token", dialStatus("ws"+strings.TrimPrefix(base, "http")+"/api/pool/relay", http.Header{"Authorization": {"Bearer " + agent}}) == 403)

	raw, _, err := websocket.Dial(ctx, ws, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + full}}})
	if err == nil {
		raw.SetReadLimit(1 << 20)
		_ = raw.Write(ctx, websocket.MessageText, []byte("{bad\n\n{\"id\":5,\"method\":\"test.echo\",\"params\":[1, 2]}\n{\"id\":6,\"method\":\"test.echo\"}\n"))
		seen := ""
		for i := 0; i < 3; i++ {
			_, b, err := raw.Read(ctx)
			if err != nil {
				break
			}
			seen += string(b)
		}
		check("several lines in one message", strings.Contains(seen, `{"id":0,"err":{"code":"invalid_request","message":"malformed json frame"}}`+"\n") &&
			strings.Contains(seen, `{"id":5,"ok":[1, 2]}`+"\n") && strings.Contains(seen, `{"id":6,"ok":null}`+"\n"), seen)
		check("ping", raw.Ping(raw.CloseRead(ctx)) == nil)
		raw.CloseNow()
	}
}

func load(base, full string, clients, streams, rounds int) {
	cs := make([]*client.Client, clients)
	for i := range cs {
		c, err := dial(base, full)
		if err != nil {
			fmt.Println("dial", i, err)
			os.Exit(1)
		}
		cs[i] = c
	}
	ctx := context.Background()
	var got atomic.Int64
	var mu sync.Mutex
	var lat []time.Duration
	perRound := 20
	want := int64(clients * streams * rounds * perRound)
	done := make(chan struct{})
	t0 := time.Now()
	for _, c := range cs {
		for k := 0; k < streams; k++ {
			s, err := c.Subscribe(ctx, "subscribe.events", nil)
			if err != nil {
				fmt.Println("subscribe", err)
				os.Exit(1)
			}
			go func() {
				var own []time.Duration
				for {
					var ev struct{ Stamp int64 }
					ok, err := s.Next(&ev)
					if !ok || err != nil {
						break
					}
					own = append(own, time.Since(t0)-time.Duration(ev.Stamp))
					if got.Add(1) == want {
						close(done)
					}
					if len(own) == rounds*perRound {
						break
					}
				}
				mu.Lock()
				lat = append(lat, own...)
				mu.Unlock()
			}()
		}
	}
	for {
		var subs struct{ Count int }
		if err := cs[0].Call(ctx, "test.subscribers", nil, &subs); err != nil || subs.Count == clients*streams {
			break
		}
	}
	// Unary calls from every client while the streams run.
	var unary []time.Duration
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range cs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var own []time.Duration
			for {
				select {
				case <-stop:
					mu.Lock()
					unary = append(unary, own...)
					mu.Unlock()
					return
				default:
				}
				s := time.Now()
				if err := c.Call(ctx, "test.echo", map[string]int{"n": 1}, nil); err != nil {
					fmt.Println("echo", err)
					return
				}
				own = append(own, time.Since(s))
				time.Sleep(time.Millisecond)
			}
		}()
	}
	start := time.Now()
	dropped := 0
	for r := 0; r < rounds; r++ {
		var pub struct{ Dropped int }
		if err := cs[r%clients].Call(ctx, "test.publish", map[string]any{"count": perRound, "stamp": int64(time.Since(t0))}, &pub); err != nil {
			fmt.Println("publish", err)
			os.Exit(1)
		}
		dropped += pub.Dropped
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
	}
	took := time.Since(start)
	close(stop)
	wg.Wait()
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	pct := func(d []time.Duration, p float64) time.Duration {
		if len(d) == 0 {
			return 0
		}
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		return d[int(float64(len(d)-1)*p)]
	}
	fmt.Printf("clients=%d streams=%d items=%d/%d dropped=%d in %v (%.0f/s) item p50=%v p99=%v | unary calls=%d p50=%v p99=%v max=%v\n",
		clients, clients*streams, got.Load(), want, dropped, took.Round(time.Millisecond), float64(got.Load())/took.Seconds(),
		pct(lat, .5).Round(time.Microsecond), pct(lat, .99).Round(time.Microsecond),
		len(unary), pct(unary, .5).Round(time.Microsecond), pct(unary, .99).Round(time.Microsecond), pct(unary, 1).Round(time.Microsecond))
	for _, c := range cs {
		_ = c.Close()
	}
	if got.Load() != want {
		failed++
	}
}

func main() {
	a := os.Args
	time.AfterFunc(50*time.Second, func() { fmt.Println("FAIL  gave up after 50 s"); os.Exit(1) })
	http.DefaultClient.Timeout = 5 * time.Second
	switch a[1] {
	case "check":
		checks(a[2], a[3], a[4])
	case "sub":
		c, err := dial(a[2], a[3])
		if err != nil {
			panic(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		s, err := c.Subscribe(ctx, "subscribe.events", nil)
		fmt.Println("subscribed", err)
		var pub json.RawMessage
		err = c.Call(ctx, "test.publish", map[string]any{"count": 5}, &pub)
		fmt.Println("published", string(pub), err)
		for i := 0; i < 5; i++ {
			var ev json.RawMessage
			ok, err := s.NextContext(ctx, &ev)
			fmt.Println(ok, err, string(ev)[:min(len(ev), 40)])
		}
	case "load":
		n := func(i int) int { v, _ := strconv.Atoi(a[i]); return v }
		load(a[2], a[3], n(4), n(5), n(6))
	}
	if failed > 0 {
		fmt.Println(failed, "failed")
		os.Exit(1)
	}
}
