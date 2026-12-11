## Run the meetupstation-pion peer

```bash
git clone https://github.com/meetupstation/meetupstation-pion
cd meetupstation-pion
go get
go build
# as a host
./meetupstation-pion host https://meetupstation.com "room-id-123" "e2ee-key"
# as a guest
./meetupstation-pion guest https://meetupstation.com "room-id-123" "e2ee-key"
```

## Headless

`meetupstation-pion` does not depend on any desktop environment.

## Basic video/audio stream piping

### Capture the screen

```bash
ffmpeg -f x11grab -video_size 1920x1080 -framerate 25 -i $DISPLAY -threads 4 -c:v libx264 -an -preset ultrafast -tune zerolatency -g 50 -keyint_min 50 -sc_threshold 0 -pix_fmt yuv420p -profile:v baseline -level 5.0 -f rtp rtp://127.0.0.1:4006?pkt_size=1200 -f alsa -ac 2 -sample_rate 48000 -thread_queue_size 1024 -i default -preset ultrafast -vn -c:a libopus -f rtp rtp://127.0.0.1:4004?pkt_size=1200
```

### Play it back

```bash
ffplay -protocol_whitelist rtp,udp,file \
  -fflags nobuffer \
  -flags low_delay \
  -framedrop \
  -probesize 32 \
  -analyzeduration 0 \
  -sync ext \
  -max_delay 0 \
  -i remote.sdp
```

The first command above will print on the stdout SDP information, which is saved in `remote.sdp` as part of this project. Its function is to write the stream to UDP ports 4006 and 4004.  
The second command is using that `remote.sdp` to play the RTP stream back.  

### Capture the webcam/microphone instead of the screen

```bash
ffmpeg -f v4l2 -i /dev/video0 -input_format mjpeg -threads 4 -c:v libx264 -an -preset ultrafast -tune zerolatency -g 50 -keyint_min 50 -sc_threshold 0 -pix_fmt yuv420p -profile:v baseline -level 5.0 -f rtp rtp://127.0.0.1:4006?pkt_size=1200 -f alsa -ac 2 -sample_rate 48000 -i default -vn -c:a libopus -f rtp rtp://127.0.0.1:4004?pkt_size=1200
```

## Tunneling the streams through WebRTC

When there is a running `meetupstation-pion` instance connected to one or more peers, then the above streams will be tunneled through WebRTC connections. To send, use ports 4002 and 4000 in the ffmpeg commands instead of 4006 and 4004.

Two `meetupstation-pion` peers allow simultaneous streams in both directions. ffmpeg writes to 4002 and 4000 UDP ports, `meetupstation-pion` reads and sends to the peer. Then the peer `meetupstation-pion` reads this stream, writes packets to UDP ports 4006 and 4004, where another ffmpeg can read.  

## SFU

Similar to `meetupstation-web` the pion implementation also supports relaying traffic between guest peers from a single host.  

The available configurations are so much flexible. I do not aim to prepare single packaging for this application.  
Overall, the code is simple. It is easy to consult "with" Claude, and modify.  

The constant `const mirrorStreams = 0` controls the SFU behavior. If it is 0, guest peers cannot see each other. Otherwise, the first `mirrorStreams` tracks of all guests combined are relayed to all participants except the owner peer.  

## End-to-end encryption

It is off by default. A key can be obtained by visiting https://meetupstation.com and looking in the settings.

## A quirk

When the host creates a room, it receives an ephemeral key from the signaling server, becoming the owner of the room. This prevents guests from accidentally acting as host.  
The ephemeral key is kept in RAM only, so after termination, `meetupstation-pion` will lose it, and the host will lose control of the room.  
The signaling server has a 2-minute timeout before it removes the room from memory, making the room once again available for negotiation.  