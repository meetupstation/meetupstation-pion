package main

import (
	"fmt"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4/pkg/media/samplebuilder"
)

const (
	videoClockRate = 90000
	audioClockRate = 48000
	rtpMTU         = 1200
)

type frameTransformer struct {
	builder    *samplebuilder.SampleBuilder
	packetizer rtp.Packetizer
	codec      Codec
}

func newFrameTransformer(
	codec Codec,
	payloadType uint8,
	ssrc uint32,
) (*frameTransformer, error) {
	var depacketizer rtp.Depacketizer
	var payloader rtp.Payloader
	var clockRate uint32

	switch codec {
	case CodecH264:
		depacketizer = &codecs.H264Packet{}
		payloader = &codecs.H264Payloader{}
		clockRate = videoClockRate

	case CodecOpus:
		depacketizer = &codecs.OpusPacket{}
		payloader = &codecs.OpusPayloader{}
		clockRate = audioClockRate

	default:
		return nil, fmt.Errorf("unsupported codec: %d", codec)
	}

	return &frameTransformer{
		builder: samplebuilder.New(
			1024,
			depacketizer,
			clockRate,
		),
		packetizer: rtp.NewPacketizer(
			uint16(rtpMTU),
			payloadType,
			ssrc,
			payloader,
			rtp.NewRandomSequencer(),
			clockRate,
		),
		codec: codec,
	}, nil
}

func (t *frameTransformer) Push(packet *rtp.Packet, key []byte, encrypt bool) ([]*rtp.Packet, error) {
	t.builder.Push(packet.Clone())

	var result []*rtp.Packet
	var firstErr error

	for {
		sample := t.builder.Pop()
		if sample == nil {
			break
		}

		var frame []byte
		var err error

		if encrypt {
			frame, err = EncryptFrame(sample.Data, key, t.codec)
		} else {
			frame, err = DecryptFrame(sample.Data, key, t.codec)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("frame transformation: %w", err)
			}
			continue
		}
		packets := t.packetizer.Packetize(frame, 1)
		for _, p := range packets {
			p.Timestamp = sample.PacketTimestamp
		}
		result = append(result, packets...)
	}
	return result, firstErr
}
