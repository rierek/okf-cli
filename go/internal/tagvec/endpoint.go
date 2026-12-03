package tagvec

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
)

// Endpoint is the embedding service of the semantic arm: one OpenAI-compatible /v1/embeddings URL,
// the model to ask for and the environment variable that holds the bearer key ("" for none).
type Endpoint struct{ URL, Model, KeyEnv string }

// DefaultEndpoint is the setting of a user config without [embedding]: the Voyage setup the
// stored vectors of earlier versions come from.
var DefaultEndpoint = Endpoint{
	URL:    "https://api.voyageai.com/v1/embeddings",
	Model:  "voyage-3-large",
	KeyEnv: "VOYAGE_API_KEY",
}

// Request limits of every embedding call, concepts and tags: items and code points of one request.
const (
	BatchItems = 128
	BatchChars = 90000
)

const (
	embedTimeout      = 120 * time.Second
	embedQueryTimeout = 10 * time.Second
)

var embeddingKeys = []string{"endpoint", "model", "key_env"}

// LoadEndpoint reads [embedding] of the user config. Without the table it returns
// DefaultEndpoint. Another key than endpoint, model and key_env, an endpoint that is not an http
// or https URL and an empty model are invalid_input errors (exit 2); the message names the key and
// never prints a value.
func LoadEndpoint() (Endpoint, error) {
	path := catalogue.UserConfigPath()
	table, err := readUserConfig(path)
	if err != nil {
		return Endpoint{}, err
	}
	raw, ok := table["embedding"]
	if !ok {
		return DefaultEndpoint, nil
	}
	section, ok := raw.(map[string]any)
	if !ok {
		return Endpoint{}, configError(path, "[embedding] must be a table")
	}
	for key := range section {
		if !slices.Contains(embeddingKeys, key) {
			return Endpoint{}, configError(path, "[embedding] key %q is not allowed; keys are endpoint, model and key_env. "+
				"Never put a key value in a file: name an environment variable in key_env", key)
		}
	}
	var ep Endpoint
	for key, dest := range map[string]*string{"endpoint": &ep.URL, "model": &ep.Model, "key_env": &ep.KeyEnv} {
		if v, present := section[key]; present {
			s, isString := v.(string)
			if !isString {
				return Endpoint{}, configError(path, "[embedding] %s must be a string", key)
			}
			*dest = s
		}
	}
	u, err := url.Parse(ep.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Endpoint{}, configError(path, "[embedding] endpoint must be an http or https URL")
	}
	if u.User != nil { // the URL is shown in dialogs and result files
		return Endpoint{}, configError(path, "[embedding] endpoint must not hold a user name or password; name an environment variable in key_env")
	}
	if u.Scheme == "http" && ep.KeyEnv != "" && !isLoopback(u.Hostname()) {
		return Endpoint{}, configError(path, "[embedding] endpoint: a key_env key is sent over https only, or over http to localhost")
	}
	if ep.Model == "" {
		return Endpoint{}, configError(path, "[embedding] model must not be empty")
	}
	return ep, nil
}

// isLoopback reports whether host is localhost, an address of 127.0.0.0/8 or ::1.
func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func readUserConfig(path string) (map[string]any, error) {
	if !catalogue.RealFS.IsFile(path) {
		return map[string]any{}, nil
	}
	return catalogue.ReadTOML(path)
}

func configError(path, format string, args ...any) error {
	return okferr.Newf(okferr.InvalidInput, "ERROR: %s: %s", path, fmt.Sprintf(format, args...))
}

// MissingKey is the environment variable the endpoint needs and does not have: KeyEnv when it is
// named and unset or empty, "" when the endpoint needs no key or the key is there.
func (e Endpoint) MissingKey() string {
	if e.KeyEnv != "" && os.Getenv(e.KeyEnv) == "" {
		return e.KeyEnv
	}
	return ""
}

// Embed is one POST of all texts to the endpoint as documents, the vectors in the order of the
// texts. NETWORK.
func Embed(ep Endpoint, texts []string) ([][]float32, error) {
	data, err := embedRequest(ep, texts, embedTimeout)
	if err != nil {
		return nil, err
	}
	vecs := make([][]*float64, len(data))
	for i, d := range data {
		vecs[i] = d.Embedding
	}
	return narrow(vecs, len(texts))
}

// EmbedQuery is the query embedding of the semantic arm: one text, the vector as the service
// returned it (float64, no float32 rounding). NETWORK.
func EmbedQuery(ep Endpoint, text string) ([]float64, error) {
	data, err := embedRequest(ep, []string{text}, embedQueryTimeout)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || data[0].Embedding == nil {
		return nil, errors.New("malformed response")
	}
	vec := make([]float64, len(data[0].Embedding))
	for i, f := range data[0].Embedding {
		if f == nil { // the cosine of the semantic arm cannot take a null
			return nil, &Exception{"TypeError", "unsupported operand type(s) for *: 'NoneType' and 'float'"}
		}
		vec[i] = *f
	}
	return vec, nil
}

type embedding struct {
	Index     int        `json:"index"`
	Embedding []*float64 `json:"embedding"`
}

// embedRequest sends {"model", "input"} and returns data[] sorted by its index field (a response
// without the field stays in array order).
func embedRequest(ep Endpoint, texts []string, timeout time.Duration) ([]embedding, error) {
	if v := ep.MissingKey(); v != "" {
		return nil, fmt.Errorf("%s not set", v)
	}
	var body struct {
		Data []embedding `json:"data"`
	}
	payload := map[string]any{"model": ep.Model, "input": texts}
	if err := post(ep.URL, os.Getenv(ep.KeyEnv), timeout, payload, &body); err != nil {
		return nil, err
	}
	if body.Data == nil {
		return nil, errors.New("malformed response")
	}
	sort.SliceStable(body.Data, func(i, j int) bool { return body.Data[i].Index < body.Data[j].Index })
	return body.Data, nil
}
