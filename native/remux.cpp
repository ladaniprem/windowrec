#include "remux.h"

#include <chrono>
#include <stdexcept>
#include <string>
#include <vector>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/error.h>
}

namespace windowrec {
namespace {

std::string AvErrorText(int code) {
    char buf[AV_ERROR_MAX_STRING_SIZE] = {0};
    av_strerror(code, buf, sizeof(buf));
    return std::string(buf) + " (" + std::to_string(code) + ")";
}

void Check(int ret, const char* what) {
    if (ret < 0) {
        throw std::runtime_error(std::string(what) + ": " + AvErrorText(ret));
    }
}

// Frees libav* resources on every exit path (including exceptions), mirroring
// remux.rs's RemuxGuard drop order.
struct RemuxGuard {
    AVFormatContext* ictx = nullptr;
    AVFormatContext* octx = nullptr;
    AVIOContext* pb = nullptr;
    AVPacket* pkt = nullptr;

    ~RemuxGuard() {
        if (pkt) av_packet_free(&pkt);
        if (ictx) avformat_close_input(&ictx);
        if (pb) avio_closep(&pb);
        if (octx) {
            avformat_free_context(octx);
            octx = nullptr;
        }
    }
};

} // namespace

RemuxStats RemuxToSeekableMatroska(const std::string& input, const std::string& output) {
    if (input == output) {
        throw std::runtime_error("remux: input and output are the same path (" + input +
                                 "); the caller must pass a temporary path");
    }
    const auto t0 = std::chrono::steady_clock::now();
    RemuxGuard g;

    Check(avformat_open_input(&g.ictx, input.c_str(), nullptr, nullptr), "avformat_open_input");
    Check(avformat_find_stream_info(g.ictx, nullptr), "avformat_find_stream_info");

    // Muxer name, not an extension: equivalent to `-f matroska`. The `webm`
    // muxer refuses Chromium's H.264-in-WebM stream.
    Check(avformat_alloc_output_context2(&g.octx, nullptr, "matroska", output.c_str()),
          "avformat_alloc_output_context2(matroska)");
    if (!g.octx) {
        throw std::runtime_error("avformat_alloc_output_context2 did not allocate a matroska context");
    }

    // streamMap[i] = output index of input stream i, or -1 when ignored.
    const unsigned nbIn = g.ictx->nb_streams;
    std::vector<int> streamMap(nbIn, -1);
    int nbOut = 0;
    for (unsigned i = 0; i < nbIn; ++i) {
        AVStream* istream = g.ictx->streams[i];
        if (!istream || !istream->codecpar) continue;
        const AVMediaType type = istream->codecpar->codec_type;
        if (type != AVMEDIA_TYPE_VIDEO && type != AVMEDIA_TYPE_AUDIO &&
            type != AVMEDIA_TYPE_SUBTITLE) {
            continue;
        }
        AVStream* ostream = avformat_new_stream(g.octx, nullptr);
        if (!ostream) {
            throw std::runtime_error("avformat_new_stream returned NULL for stream " +
                                     std::to_string(i));
        }
        Check(avcodec_parameters_copy(ostream->codecpar, istream->codecpar),
              "avcodec_parameters_copy");
        // codec_tag belongs to the source container; matroska does not accept it.
        ostream->codecpar->codec_tag = 0;
        streamMap[i] = nbOut++;
    }
    if (nbOut == 0) {
        throw std::runtime_error("remux: no video/audio/subtitle stream in " + input);
    }

    Check(avio_open(&g.pb, output.c_str(), AVIO_FLAG_WRITE), "avio_open");
    g.octx->pb = g.pb;
    Check(avformat_write_header(g.octx, nullptr), "avformat_write_header");

    g.pkt = av_packet_alloc();
    if (!g.pkt) throw std::runtime_error("av_packet_alloc returned NULL");

    uint64_t packets = 0;
    while (true) {
        const int r = av_read_frame(g.ictx, g.pkt);
        if (r < 0) {
            // EOF or truncated stream: still write the trailer so what was read
            // stays readable and seekable up to the cut.
            break;
        }
        const int inIdx = g.pkt->stream_index;
        const int outIdx =
            (inIdx >= 0 && static_cast<size_t>(inIdx) < streamMap.size()) ? streamMap[inIdx] : -1;
        if (outIdx < 0) {
            av_packet_unref(g.pkt);
            continue;
        }
        AVStream* istream = g.ictx->streams[inIdx];
        AVStream* ostream = g.octx->streams[outIdx];
        if (!istream || !ostream) {
            av_packet_unref(g.pkt);
            continue;
        }
        av_packet_rescale_ts(g.pkt, istream->time_base, ostream->time_base);
        g.pkt->stream_index = outIdx;
        // pos describes an offset in the INPUT file; leave it invalid for output.
        g.pkt->pos = -1;
        // av_interleaved_write_frame takes ownership and unrefs the packet itself.
        Check(av_interleaved_write_frame(g.octx, g.pkt), "av_interleaved_write_frame");
        ++packets;
    }

    // Writes Cues and seeks back to patch SeekHead.
    Check(av_write_trailer(g.octx), "av_write_trailer");

    RemuxStats stats;
    stats.packets = packets;
    stats.streams = static_cast<uint32_t>(nbOut);
    stats.wallSec =
        std::chrono::duration_cast<std::chrono::duration<double>>(std::chrono::steady_clock::now() - t0)
            .count();
    return stats;
}

} // namespace windowrec
