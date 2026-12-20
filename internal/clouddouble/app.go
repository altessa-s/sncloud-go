// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package clouddouble

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/altessa-s/sncloud-go/internal/domain"
)

const (
	// defaultSnowflakeBase is the first id the emulated cloud hands out.
	defaultSnowflakeBase int64 = 900000000000000000
	// defaultInboxCreatedMS is the creation time of the default inbox list, in milliseconds.
	defaultInboxCreatedMS int64 = 1773000000000

	// keyTaskListID is the wire key "taskListId".
	keyTaskListID = "taskListId"
	// keyTaskID is the wire key "taskId".
	keyTaskID = "taskId"
	// keyCreateTime is the wire key "createTime".
	keyCreateTime = "createTime"
	// keySummaryDOList is the wire key "summaryDOList".
	keySummaryDOList = "summaryDOList"
	// keyTotalPages is the wire key "totalPages".
	keyTotalPages = "totalPages"
	// keyDataType is the wire key "dataType".
	keyDataType = "dataType"
	// keyInnerName is the wire key "innerName".
	keyInnerName = "innerName"
	// keyS3Auth is the wire key "s3Authorization".
	keyS3Auth = "s3Authorization"
	// keyXAmzDate is the wire key "xamzDate".
	keyXAmzDate = "xamzDate"
	// keyAPIServer is the wire key "apiServer".
	keyAPIServer = "apiServer"
	// keyMD5 is the wire key "md5".
	keyMD5 = "md5"
	// keyCode is the wire key "code".
	keyCode = "code"
	// keyMessageType is the wire key "messageType".
	keyMessageType = "messageType"
	// keyIsDeleted is the wire key "isDeleted".
	keyIsDeleted = "isDeleted"

	// syntheticSummaryS3Auth is the synthetic storage authorization of a summary.
	syntheticSummaryS3Auth = "AWS4-HMAC-SHA256 synthetic"
	// syntheticSummaryAmzDate is the synthetic storage date of a summary.
	syntheticSummaryAmzDate = "20261004T043924Z"

	// flagDeleted is the wire value of a deleted row.
	flagDeleted = "Y"
	// flagUndeleted is the wire value of a row that is not deleted.
	flagUndeleted = "N"

	// eventFiles is the socket event name of file changes.
	eventFiles = "ServerMessage"
	// eventTodo is the socket event name of task changes.
	eventTodo = "to-do"
	// eventDigest is the socket event name of digest changes.
	eventDigest = "digest"
	// msgQuery is the message type of a query.
	msgQuery = "QUERY"
	// msgAddDigest is the message type of a digest creation.
	msgAddDigest = "ADD_DIGEST"
	// msgUpdDigest is the message type of a digest update.
	msgUpdDigest = "UPDATE_DIGEST"
	// msgDelDigest is the message type of a digest deletion.
	msgDelDigest = "DELETE_DIGEST"
)

// appState is the state of the emulated app services.
type appState struct {
	nextSnow   int64
	taskLists  map[string]map[string]any
	listOrder  []string
	tasks      map[string]map[string]any
	taskOrder  []string
	groups     map[int64]map[string]any
	groupOrder []int64
	digests    map[int64]map[string]any
	digestOrd  []int64
	tags       map[int64]map[string]any
	tagOrder   []int64
	hwObjects  map[string][]byte
	hwUploads  map[string]map[int][]byte
	subs       map[*feedSub]struct{}
}

// initServices creates the state of the app services.
func (c *Cloud) initServices() {
	s := &appState{
		nextSnow:  defaultSnowflakeBase,
		taskLists: make(map[string]map[string]any),
		tasks:     make(map[string]map[string]any),
		groups:    make(map[int64]map[string]any),
		digests:   make(map[int64]map[string]any),
		tags:      make(map[int64]map[string]any),
		hwObjects: make(map[string][]byte),
		hwUploads: make(map[string]map[int][]byte),
		subs:      make(map[*feedSub]struct{}),
	}
	s.taskLists["1"] = map[string]any{
		keyTaskListID:  "1",
		"title":        "Inbox",
		"lastModified": int64(0),
		keyCreateTime:  defaultInboxCreatedMS,
		keyIsDeleted:   flagUndeleted,
	}
	s.listOrder = append(s.listOrder, "1")
	c.state = s
}

// closeServices ends the connections of the app services.
func (c *Cloud) closeServices() {
	c.mu.Lock()

	subs := make([]*feedSub, 0, len(c.state.subs))
	for sub := range c.state.subs {
		subs = append(subs, sub)
	}
	c.mu.Unlock()

	for _, sub := range subs {
		sub.close()
	}
}

// serveServices answers the Socket.IO endpoint, the summary storage and the app service calls, and reports whether it handled the request.
func (c *Cloud) serveServices(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.URL.Path == "/socket.io/" {
		c.serveSocketIO(w, r)
		return true
	}

	if after, ok := strings.CutPrefix(path, "oss/summary/"); ok {
		c.serveSummaryStorage(w, r, after)
		return true
	}

	if path == domain.PathS3Auth && r.Method == http.MethodPost {
		c.mu.Lock()
		_, ok := c.requireAppAuth(w, r)
		c.mu.Unlock()

		if ok {
			Reply(w, map[string]any{keyS3Auth: syntheticSummaryS3Auth, keyXAmzDate: syntheticSummaryAmzDate})
		}

		return true
	}

	if strings.HasPrefix(path, "file/schedule/") {
		c.serveTasks(w, r, path)
		return true
	}

	if strings.HasPrefix(path, "file/") && strings.Contains(path, "summary") {
		c.serveDigests(w, r, path)
		return true
	}

	return false
}

// requireAppAuth validates app-host headers and bearer token under c.mu.
// It returns the caller's socket device type parsed from the channel header.
func (c *Cloud) requireAppAuth(w http.ResponseWriter, r *http.Request) (originType string, ok bool) {
	if r.Header.Get("version") != domain.ProtocolVersion || r.Header.Get("equipmentNo") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return "", false
	}

	token := r.Header.Get(domain.AccessTokenHeader)
	if !c.tokens[token] {
		Refuse(w, "E0712")
		return "", false
	}

	ch := r.Header.Get("channel")
	if rest, hasPrefix := strings.CutPrefix(ch, token+"_"); hasPrefix {
		if idx := strings.LastIndexByte(rest, '_'); idx > 0 {
			originType = rest[:idx]
		}
	}

	return originType, true
}

// decodeJSONObject decodes the request body as a JSON object and answers 400 when it is not one.
func decodeJSONObject(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	return decodeObject[map[string]any](w, r)
}

// decodeObject rejects null and multiple documents before any handler mutates state.
func decodeObject[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()

	var body *T
	if dec.Decode(&body) != nil || body == nil {
		w.WriteHeader(http.StatusBadRequest)

		var zero T

		return zero, false
	}

	if _, err := dec.Token(); err != io.EOF {
		w.WriteHeader(http.StatusBadRequest)

		var zero T

		return zero, false
	}

	return *body, true
}

// nextIDLocked returns the next id. The caller holds the lock.
func (c *Cloud) nextIDLocked() int64 {
	c.state.nextSnow++
	return c.state.nextSnow
}
