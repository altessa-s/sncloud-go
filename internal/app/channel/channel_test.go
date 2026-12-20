// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package channel

import (
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
	"github.com/altessa-s/sncloud-go/internal/porttest"
)

// makeChannel returns an official-host Channel over a scripted transport that replays steps in order, with a fixed fake clock.
func makeChannel(steps ...porttest.Step) (*Channel, *porttest.Transport) {
	tr := &porttest.Transport{Steps: steps}
	return New(domain.Official(), tr, &porttest.Clock{Time: time.Unix(100, 0)}, domain.DefaultRetryPolicy()), tr
}

// handshake returns a transport step that answers the XSRF handshake with the XSRF cookie token, the header "header-"+token and a SESSION cookie.
func handshake(token string) porttest.Step {
	return porttest.Step{
		Response: port.Response{
			Status:  200,
			Header:  port.Header{domain.XSRFHeader: {"header-" + token}},
			Cookies: []port.Cookie{{Name: domain.XSRFCookie, Value: token}, {Name: "SESSION", Value: "synthetic"}},
		},
	}
}
