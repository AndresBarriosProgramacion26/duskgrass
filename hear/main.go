//go:build windows && amd64

// Duskgrass-hear turns speech into text on this PC, for dictation. Duskgrass starts it, hands it sound on its input and reads
// the words from its output. It opens no port, reads nothing but the model and writes no file. It ends when its input does,
// and with it goes the memory the model took. The engine is sherpa-onnx (Apache 2.0, github.com/k2-fsa/sherpa-onnx), the
// model NVIDIA's Parakeet TDT 0.6B v3 (CC BY 4.0). It is a program of its own because the engine is C++.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-windows"
)

const most = 16000 * 40 // samples in one piece; Duskgrass cuts long speech into shorter ones

func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	in := func(name string) string { return filepath.Join(os.Args[1], name) }
	for _, f := range []string{"encoder.int8.onnx", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt"} {
		if _, err := os.Stat(in(f)); err != nil {
			os.Exit(3)
		}
	}
	c := sherpa.OfflineRecognizerConfig{DecodingMethod: "greedy_search"}
	c.FeatConfig = sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80}
	c.ModelConfig.Transducer = sherpa.OfflineTransducerModelConfig{Encoder: in("encoder.int8.onnx"), Decoder: in("decoder.int8.onnx"), Joiner: in("joiner.int8.onnx")}
	c.ModelConfig.Tokens = in("tokens.txt")
	c.ModelConfig.ModelType = "nemo_transducer"
	c.ModelConfig.Provider = "cpu"
	c.ModelConfig.NumThreads = max(1, min(4, runtime.NumCPU()/2))
	r := sherpa.NewOfflineRecognizer(&c)
	if r == nil {
		os.Exit(4)
	}
	out := json.NewEncoder(os.Stdout)
	out.Encode(map[string]bool{"ready": true})
	from := bufio.NewReader(os.Stdin)
	for {
		var n uint32
		if binary.Read(from, binary.LittleEndian, &n) != nil || n == 0 || n > most {
			return
		}
		sound := make([]int16, n)
		if binary.Read(from, binary.LittleEndian, sound) != nil {
			return
		}
		samples := make([]float32, n)
		for i, v := range sound {
			samples[i] = float32(v) / 32768
		}
		s := sherpa.NewOfflineStream(r)
		s.AcceptWaveform(16000, samples)
		r.Decode(s)
		err := out.Encode(map[string]string{"text": s.GetResult().Text})
		sherpa.DeleteOfflineStream(s)
		clear(sound)
		clear(samples)
		if err != nil && err != io.EOF {
			return
		}
	}
}
