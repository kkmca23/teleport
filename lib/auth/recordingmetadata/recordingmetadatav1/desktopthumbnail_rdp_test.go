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
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apievents "github.com/gravitational/teleport/api/types/events"
	"github.com/gravitational/teleport/lib/srv/desktop/rdpstate/rdpstatetest"
)

func TestDesktopThumbnailGenerator_HandleEvent(t *testing.T) {
	startTime := time.Now()

	t.Run("desktop recording events update state", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 800, 600)))

		img := gen.rdpstate.Image()
		require.NotNil(t, img)
		require.Equal(t, 800, img.Bounds().Dx())
		require.Equal(t, 600, img.Bounds().Dy())
	})

	t.Run("bitmap updates are processed", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 100, 100)))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White))))

		img := gen.rdpstate.Image()
		require.NotNil(t, img)

		r, g, b, a := img.At(0, 0).RGBA()
		require.Equal(t, uint32(0xFFFF), r)
		require.Equal(t, uint32(0xFFFF), g)
		require.Equal(t, uint32(0xFFFF), b)
		require.Equal(t, uint32(0xFFFF), a)
	})
}

func TestDesktopThumbnailGenerator_ProduceThumbnail(t *testing.T) {
	startTime := time.Now()

	t.Run("produces valid PNG thumbnail", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 800, 600)))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White))))

		thumb, err := gen.produceThumbnail()
		require.NoError(t, err)
		require.NotNil(t, thumb)

		require.NotEmpty(t, thumb.Png)
		_, err = png.Decode(bytes.NewReader(thumb.Png))
		require.NoError(t, err)

		require.Equal(t, int32(800), thumb.ScreenWidth)
		require.Equal(t, int32(600), thumb.ScreenHeight)
	})

	t.Run("cursor position is captured", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 100, 100)))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildNewPointerPDU(2, 2, 0, 0, rdpstatetest.BGRARed))))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(2*time.Second), rdpstatetest.BuildPointerPositionPDU(50, 60))))

		thumb, err := gen.produceThumbnail()
		require.NoError(t, err)

		require.True(t, thumb.CursorVisible)
		require.Equal(t, int32(50), thumb.CursorX)
		require.Equal(t, int32(60), thumb.CursorY)
	})

	t.Run("hidden cursor is reflected in thumbnail", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 100, 100)))

		thumb, err := gen.produceThumbnail()
		require.NoError(t, err)
		require.False(t, thumb.CursorVisible)
	})

	t.Run("no image returns error", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		_, err := gen.produceThumbnail()
		require.Error(t, err)
	})

	t.Run("snapshots are independent after more updates", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 100, 100)))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White))))

		thumb1, err := gen.produceThumbnail()
		require.NoError(t, err)

		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(2*time.Second), rdpstatetest.BuildBitmapPDU(10, 10, 4, 2, rdpstatetest.RGB565Red))))

		thumb2, err := gen.produceThumbnail()
		require.NoError(t, err)

		require.NotEqual(t, thumb1.Png, thumb2.Png, "thumbnails should differ after more updates")
	})

	t.Run("cursor visible triggers crop zoom", func(t *testing.T) {
		gen := newDesktopThumbnailGenerator()

		require.NoError(t, gen.handleEvent(desktopServerHelloEvent(t, startTime, 1920, 1080)))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(1*time.Second), rdpstatetest.BuildBitmapPDU(0, 0, 4, 2, rdpstatetest.RGB565White))))

		thumbNoCursor, err := gen.produceThumbnail()
		require.NoError(t, err)

		// Make cursor visible at center of screen.
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(2*time.Second), rdpstatetest.BuildNewPointerPDU(2, 2, 0, 0, rdpstatetest.BGRARed))))
		require.NoError(t, gen.handleEvent(desktopFastPathEvent(t, startTime.Add(3*time.Second), rdpstatetest.BuildPointerPositionPDU(960, 540))))

		thumbWithCursor, err := gen.produceThumbnail()
		require.NoError(t, err)

		require.NotEqual(t, thumbNoCursor.Png, thumbWithCursor.Png)
		require.True(t, thumbWithCursor.CursorVisible)
	})
}

// desktopServerHelloEvent creates a DesktopRecording event containing a TDPB ServerHello message.
func desktopServerHelloEvent(t *testing.T, eventTime time.Time, width, height uint32) *apievents.DesktopRecording {
	t.Helper()

	evt := rdpstatetest.EncodeTDPBServerHello(t, width, height)
	evt.Metadata = apievents.Metadata{Type: "desktop.recording", Time: eventTime}

	return evt
}

// desktopFastPathEvent creates a DesktopRecording event containing a TDPB FastPathPDU message.
func desktopFastPathEvent(t *testing.T, eventTime time.Time, pdu []byte) *apievents.DesktopRecording {
	t.Helper()

	evt := rdpstatetest.EncodeTDPBFastPathPDU(t, pdu)
	evt.Metadata = apievents.Metadata{Type: "desktop.recording", Time: eventTime}

	return evt
}