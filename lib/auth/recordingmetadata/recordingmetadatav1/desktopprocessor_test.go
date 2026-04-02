//go:build desktop_access_rdp || rust_rdp_decoder

/**
 * Teleport
 * Copyright (C) 2026 Gravitational, Inc.
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>.
 */

package recordingmetadatav1

import (
	"bytes"
	"image/png"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	pb "github.com/gravitational/teleport/api/gen/proto/go/teleport/recordingmetadata/v1"
	apievents "github.com/gravitational/teleport/api/types/events"
	"github.com/gravitational/teleport/lib/auth/recordingmetadata"
	"github.com/gravitational/teleport/lib/srv/desktop/rdpstate/rdpstatetest"
)

func newTestDesktopProcessor(duration time.Duration) recordingProcessor {
	return newRecordingProcessor(&nopCloser{io.Discard}, slog.Default(), recordingmetadata.SessionTypeDesktop, duration)
}

func TestDesktopRecordingProcessor(t *testing.T) {
	startTime := time.Now()

	tests := []struct {
		name              string
		events            []apievents.AuditEvent
		expectedMetadata  func(t *testing.T, metadata *pb.SessionRecordingMetadata)
		expectedThumbnail func(t *testing.T, thumbnail *pb.SessionRecordingThumbnail)
	}{
		{
			name:   "basic session with desktop recording events",
			events: generateBasicDesktopSession(t, startTime),
			expectedMetadata: func(t *testing.T, metadata *pb.SessionRecordingMetadata) {
				require.NotNil(t, metadata)
			},
			expectedThumbnail: func(t *testing.T, thumbnail *pb.SessionRecordingThumbnail) {
				require.NotNil(t, thumbnail)
				require.NotEmpty(t, thumbnail.Png)

				_, err := png.Decode(bytes.NewReader(thumbnail.Png))
				require.NoError(t, err)
			},
		},
		{
			name:   "thumbnail captures screen dimensions",
			events: generateBasicDesktopSession(t, startTime),
			expectedThumbnail: func(t *testing.T, thumbnail *pb.SessionRecordingThumbnail) {
				require.NotNil(t, thumbnail)
				require.Equal(t, int32(800), thumbnail.ScreenWidth)
				require.Equal(t, int32(600), thumbnail.ScreenHeight)
			},
		},
		{
			name:   "thumbnail captures cursor state",
			events: generateDesktopSessionWithCursor(t, startTime),
			expectedThumbnail: func(t *testing.T, thumbnail *pb.SessionRecordingThumbnail) {
				require.NotNil(t, thumbnail)
				require.True(t, thumbnail.CursorVisible)
				require.Equal(t, int32(400), thumbnail.CursorX)
				require.Equal(t, int32(300), thumbnail.CursorY)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lastEventTime := tt.events[len(tt.events)-1].GetTime()
			duration := lastEventTime.Sub(startTime)

			processor := newTestDesktopProcessor(duration)

			for _, evt := range tt.events {
				require.NoError(t, processor.handleEvent(evt))
			}

			metadata, thumbnail := processor.collect()

			if tt.expectedMetadata != nil {
				tt.expectedMetadata(t, metadata)
			}

			if tt.expectedThumbnail != nil {
				tt.expectedThumbnail(t, thumbnail)
			}
		})
	}
}

func generateBasicDesktopSession(t *testing.T, startTime time.Time) []apievents.AuditEvent {
	t.Helper()

	return []apievents.AuditEvent{
		desktopServerHelloEvent(t, startTime, 800, 600),
		desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White)),
		desktopFastPathEvent(t, startTime.Add(2*time.Second), rdpstatetest.BuildBitmapPDU(10, 10, 4, 2, rdpstatetest.RGB565Red)),
		desktopFastPathEvent(t, startTime.Add(10*time.Second), rdpstatetest.BuildBitmapPDU(20, 20, 4, 2, rdpstatetest.RGB565White)),
	}
}

func generateDesktopSessionWithCursor(t *testing.T, startTime time.Time) []apievents.AuditEvent {
	t.Helper()

	return []apievents.AuditEvent{
		desktopServerHelloEvent(t, startTime, 800, 600),
		desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White)),
		desktopFastPathEvent(t, startTime.Add(2*time.Second), rdpstatetest.BuildNewPointerPDU(2, 2, 0, 0, rdpstatetest.BGRARed)),
		desktopFastPathEvent(t, startTime.Add(3*time.Second), rdpstatetest.BuildPointerPositionPDU(400, 300)),
		desktopFastPathEvent(t, startTime.Add(10*time.Second), rdpstatetest.BuildBitmapPDU(10, 10, 4, 2, rdpstatetest.RGB565White)),
	}
}