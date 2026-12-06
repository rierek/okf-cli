package tagvec

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Exception is an error that Python raises after the embed call has returned: the response holds a
// JSON null where a number belongs, json.loads keeps it as None and the code that uses the vector
// (struct.pack in pack_vec, the arithmetic of the cosine) fails on it. embed_resilient never sees
// it, so EmbedResilient does not retry it, and a query embed that fails so does not degrade the
// semantic arm: it ends the command, as the exception does. Class and Message are the name and the
// text of the Python exception.
type Exception struct{ Class, Message string }

func (e *Exception) Error() string { return e.Class + ": " + e.Message }

// narrow checks the vectors of a response against the texts that were sent and rounds each
// number to float32, as struct.pack('<f') does with the double that json.loads returns. A null
// element is refused as struct.pack refuses None.
func narrow(vecs [][]*float64, texts int) ([][]float32, error) {
	if vecs == nil {
		return nil, errors.New("malformed response")
	}
	if len(vecs) != texts {
		return nil, fmt.Errorf("response holds %d embeddings for %d texts", len(vecs), texts)
	}
	out := make([][]float32, len(vecs))
	for i, v := range vecs {
		if v == nil {
			return nil, errors.New("malformed response")
		}
		out[i] = make([]float32, len(v))
		for j, f := range v {
			if f == nil {
				return nil, &Exception{"error", "required argument is not a float"}
			}
			out[i][j] = float32(*f)
		}
	}
	return out, nil
}

// maxResponseBytes caps what post reads of an answer; a longer body is a malformed response.
var maxResponseBytes int64 = 64 << 20

// post sends payload as JSON to url (with a bearer key when key is not empty) and decodes the
// answer into out. Every failure is an error whose text names the cause in a few lower-case
// words. The client lives for one call: the binary pays nothing for it unless it embeds.
func post(url, key string, timeout time.Duration, payload, out any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return errors.New("malformed request")
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return errors.New("malformed request")
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// A redirect would carry the bearer key to another host: the 30x answer is the result.
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return transportError(err, timeout)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		text := http.StatusText(resp.StatusCode)
		if text == "" {
			text = strings.TrimSpace(strings.TrimPrefix(resp.Status, fmt.Sprint(resp.StatusCode)))
		}
		return fmt.Errorf("HTTP %d %s", resp.StatusCode, text)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return timeoutError(timeout)
		}
		return errors.New("malformed response")
	}
	return nil
}

func timeoutError(d time.Duration) error { return fmt.Errorf("timeout after %ds", int(d.Seconds())) }

// transportError names the cause of a failed request without the vocabulary of the Go net
// stack.
func transportError(err error, timeout time.Duration) error {
	var dns *net.DNSError
	var ne net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return errors.New("connection refused")
	case errors.As(err, &dns):
		return errors.New("unknown host")
	case errors.As(err, &ne) && ne.Timeout():
		return timeoutError(timeout)
	case errors.Is(err, syscall.ECONNRESET):
		return errors.New("connection reset")
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New("connection closed")
	}
	return errors.New("connection failed")
}

// PackVec is Python pack_vec: the float32 blob of the cache, little-endian, 4 bytes a number.
func PackVec(vec []float32) []byte {
	out := make([]byte, 4*len(vec))
	for i, f := range vec {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(f))
	}
	return out
}

// Batches is Python batches: items cut into request-sized pieces, bounded by both the item
// count and the total text length in code points. A single item that alone exceeds maxChars is
// still a batch of its own.
func Batches(items []Triple, maxItems, maxChars int) [][]Triple {
	var out [][]Triple
	var cur []Triple
	chars := 0
	for _, item := range items {
		n := utf8.RuneCountInString(item.Text)
		if len(cur) > 0 && (len(cur) >= maxItems || chars+n > maxChars) {
			out = append(out, cur)
			cur, chars = nil, 0
		}
		cur = append(cur, item)
		chars += n
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// sleep is time.Sleep; a variable so that the retry ladder can be exercised without waiting.
var sleep = time.Sleep

// EmbedResilient is Python embed_resilient: the vectors for texts, or nil when the batch is
// unrecoverable. Up to three attempts with an exponential backoff of 2, 4 and 8 seconds; from
// the second failure on every text is cut to half its length (at least 500 code points), as a
// 400 of these endpoints usually means an over-long input. Each failure and the final give-up
// are reported on progress; the run goes on with the next batch. An *Exception is none of these
// failures: Python raises it after embed_resilient has returned, so it is returned at once, unretried.
func EmbedResilient(embed func([]string) ([][]float32, error), texts []string, label string, progress io.Writer) ([][]float32, error) {
	delay := 2 * time.Second
	for attempt := range 3 {
		vecs, err := embed(texts)
		if err == nil {
			return vecs, nil
		}
		var exception *Exception
		if errors.As(err, &exception) {
			return nil, err
		}
		fmt.Fprintf(progress, "    retry %d (%d texts) %s: %s\n", attempt+1, len(texts), label, err)
		sleep(delay)
		delay *= 2
		if attempt >= 1 {
			cut := make([]string, len(texts))
			for i, t := range texts {
				cut[i] = head(t, max(utf8.RuneCountInString(t)/2, 500))
			}
			texts = cut
		}
	}
	fmt.Fprintf(progress, "    SKIPPED %s — %d text(s) left unembedded\n", label, len(texts))
	return nil, nil
}

// head is the first n code points of s (Python s[:n]).
func head(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
