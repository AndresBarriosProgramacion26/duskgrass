# Cuts the two close-ups of the real product that the film shows. python3 -I release/studio/story/prep.py <work>
import glob, os, sys
from PIL import Image

work = sys.argv[1]
os.makedirs(os.path.join(work, 'real'), exist_ok=True)
# name, captured shot, the part of the 1280x720 page to show, brightness (the program's dark screens are lifted so a phone can read them), and only the last frame or all
for name, shot, box, light, still in (('flower', 'flower', (270, 560, 420, 720), 100, False),
                                             ('ask', 'type', (380, 200, 620, 455), 150, True),
                                             ('list', 'list', (40, 172, 320, 470), 165, True)):
    frames = sorted(glob.glob(os.path.join(work, 'frames', shot, '*.jpg')))
    assert frames, 'capture ' + shot + ' first'
    for i, f in enumerate(frames[-1:] if still else frames):
        im = Image.open(f).resize((640, 680), Image.LANCZOS, box=[v * Image.open(f).width / 1280 for v in box])
        im.point(lambda v: min(255, v * light // 100)).save(os.path.join(work, 'real', f'{name}{i:04d}.jpg'), quality=92)
