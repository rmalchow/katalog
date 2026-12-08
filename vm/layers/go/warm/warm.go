// Package warm exists only to fill the go layer's build cache at image build
// time (vm/Dockerfile, stage go-warm): it imports the standard packages katas
// use most, so a learner's first go vet / go test compiles only their own code.
package warm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

var _ = []any{
	bufio.NewReader, bytes.NewBuffer, context.Background, json.Marshal, errors.New,
	fmt.Sprintf, io.Copy, log.Printf, maps.Keys[map[int]int], math.Sqrt, rand.IntN,
	http.NewRequest, os.Getenv, filepath.Join, regexp.MustCompile, slices.Sort[[]int],
	sort.Ints, strconv.Itoa, strings.Fields, new(sync.WaitGroup), new(atomic.Int64),
	time.Now, unicode.IsLetter,
}
