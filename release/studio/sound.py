# Music and effects, made from nothing but sine waves and noise, so they are ours. python3 -I release/studio/sound.py out.wav manifest.json
import json, sys, wave
import numpy as np

out, man = sys.argv[1], json.load(open(sys.argv[2]))
R = 48000
total = man['secs']
n = int(total * R)
mix = np.zeros((n, 2), np.float32)
rng = np.random.default_rng(7)
hz = lambda m: 440 * 2 ** ((m - 69) / 12)

def add(at, sig, pan=0.0, gain=1.0):
    i = int(at * R)
    sig = sig[:max(0, n - i)]
    mix[i:i + len(sig), 0] += (sig * gain * np.sqrt((1 - pan) / 2)).astype(np.float32)
    mix[i:i + len(sig), 1] += (sig * gain * np.sqrt((1 + pan) / 2)).astype(np.float32)

def t(secs): return np.arange(int(secs * R)) / R

def pad(note, secs):
    x = t(secs)
    env = np.minimum(1, x / 1.6) * np.minimum(1, (secs - x) / 1.6)
    s = sum(a * np.sin(2 * np.pi * hz(note) * k * (1 + d) * x + k) for k, a in ((1, 1), (2, .28), (3, .08)) for d in (-.0025, .0025))
    return s * env * (1 + .08 * np.sin(2 * np.pi * .23 * x))

def pluck(note, secs=1.8):
    x = t(secs)
    env = np.minimum(1, x / .006) * np.exp(-x * 3.2)
    return env * (np.sin(2 * np.pi * hz(note) * x) + .35 * np.sin(2 * np.pi * hz(note) * 2 * x) * np.exp(-x * 5) + .12 * np.sin(2 * np.pi * hz(note) * 3.01 * x) * np.exp(-x * 9))

def swish(secs=.55):
    x = t(secs)
    noise = rng.standard_normal(len(x))
    k = 40
    soft = np.convolve(noise, np.ones(k) / k, 'same') - np.convolve(noise, np.ones(k * 8) / (k * 8), 'same')
    return soft * np.sin(np.pi * x / secs) ** 3

def tick():
    x = t(.035)
    return rng.standard_normal(len(x)) * np.exp(-x * 260) + .4 * np.sin(2 * np.pi * 1900 * x) * np.exp(-x * 180)

# A minor, F, C, G, and home to C for the name
chords = [[45, 57, 60, 64, 71], [41, 57, 60, 64, 69], [48, 55, 60, 64, 71], [43, 55, 59, 62, 69], [48, 55, 60, 64, 67, 74]]
span = total / len(chords)
for i, chord in enumerate(chords):
    for j, note in enumerate(chord):
        add(max(0, i * span - .8), pad(note, min(span + 1.6, total - max(0, i * span - .8))), pan=(j % 2 * 2 - 1) * .35, gain=.05 if j else .085)

# a slow heartbeat of soft plucks, one bar apart
tune = [76, 72, 79, 74, 76, 72, 81, 79]
for i in range(int(total / .9)):
    add(.45 + i * .9, pluck(tune[i % len(tune)]), pan=(-1) ** i * .25, gain=.07)

for c in man['cuts'][1:]:
    add(c - .28, swish(), gain=.16)
for i, at in enumerate(man['ticks']):
    add(at, tick(), pan=rng.uniform(-.2, .2), gain=.09)
for i, at in enumerate(man['blooms']):
    for k, note in enumerate((76 + i % 3 * 2, 83 + i % 3 * 2, 88)):
        add(at + k * .07, pluck(note, 2.2), pan=(k - 1) * .4, gain=.14)

def scratch(secs):  # a marker on paper
    x = t(secs)
    noise = np.diff(rng.standard_normal(len(x) + 1))
    noise = np.convolve(noise, np.ones(6) / 6, 'same')
    return noise * np.minimum(1, x / .03) * np.minimum(1, (secs - x) / .05) * (.7 + .3 * np.sin(2 * np.pi * 23 * x))

def thump():  # paper slapped down
    x = t(.3)
    return np.sin(2 * np.pi * 90 * x) * np.exp(-x * 22) + .5 * rng.standard_normal(len(x)) * np.exp(-x * 90)

for at, secs in man.get('scratches', []):
    add(at, scratch(secs), pan=rng.uniform(-.2, .2), gain=.3)
for at in man.get('thumps', []):
    add(at, thump(), gain=.35)

# a small room
for delay, g in ((.113, .22), (.197, .16), (.311, .11)):
    d = int(delay * R)
    mix[d:] += mix[:-d, ::-1] * g
fade = np.minimum(1, np.arange(n) / (R * .3)) * np.minimum(1, (n - np.arange(n)) / (R * 1.5))
mix *= fade[:, None]
mix *= .7 / np.abs(mix).max()
with wave.open(out, 'wb') as w:
    w.setnchannels(2); w.setsampwidth(2); w.setframerate(R)
    w.writeframes((mix * 32767).astype('<i2').tobytes())
