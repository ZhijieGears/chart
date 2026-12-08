// The native measurement of resvg 0.51.0 for the part png (devkit README, bench/native.yaml): the SVG of each drawn
// case of tests/cases/render.json (vl-convert's in tests/sources/vl-convert-render.json, which the Gear's equals but
// for its title and desc), drawn at the case's scale with the Gear's fonts and the Gear's fallback to the face of the
// nearest weight (fonts/fonts.go), timed in process with a counting allocator, and checked against vl-convert's PNG
// as bench/adapt/chartcase checks the Go candidates. Prints `value <ns/value> <cpu-ns/value> <B/value>` per sample,
// `mem <bytes>` when GEARBENCH_MEM=1, and `cases <passed>/<total>`.
use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::Arc;
use std::sync::atomic::{AtomicI64, AtomicU64, Ordering};
use std::time::Instant;

use base64::Engine;
use resvg::usvg::{self, fontdb};

struct Counting;

static ALLOCATED: AtomicU64 = AtomicU64::new(0);
static LIVE: AtomicI64 = AtomicI64::new(0);

unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        ALLOCATED.fetch_add(l.size() as u64, Ordering::Relaxed);
        LIVE.fetch_add(l.size() as i64, Ordering::Relaxed);
        unsafe { System.alloc(l) }
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        LIVE.fetch_sub(l.size() as i64, Ordering::Relaxed);
        unsafe { System.dealloc(p, l) }
    }
}

#[global_allocator]
static GLOBAL: Counting = Counting;

fn cpu_ns() -> u64 {
    let mut ru: libc::rusage = unsafe { std::mem::zeroed() };
    unsafe { libc::getrusage(libc::RUSAGE_SELF, &mut ru) };
    let t = |tv: libc::timeval| tv.tv_sec as u64 * 1_000_000_000 + tv.tv_usec as u64 * 1000;
    t(ru.ru_utime) + t(ru.ru_stime)
}

struct Case {
    svg: String,
    scale: f32,
    png: Vec<u8>,
}

// usvg 0.51.0's FontdbResolver falls back to the first face with the character whatever its weight; the Gear takes
// the nearest weight (fonts/fonts.go does it in Go).
struct Fonts {
    inner: usvg::FontdbResolver,
    db: Arc<fontdb::Database>,
    ids: Vec<fontdb::ID>,
}

impl usvg::FontResolver for Fonts {
    fn select_font(&self, font: &usvg::Font) -> Option<usvg::FontKey> {
        self.inner.select_font(font)
    }

    fn select_fallback(&self, c: char, _: &usvg::Font, used: &[usvg::FontKey]) -> Option<usvg::FontKey> {
        let base = self.db.face(*self.ids.get(used.first()?.0 as usize)?)?;
        let mut best: Option<(u32, usize)> = None;
        for (i, id) in self.ids.iter().enumerate() {
            if used.contains(&usvg::FontKey(i as u64)) {
                continue;
            }
            let f = self.db.face(*id)?;
            let has = self
                .db
                .with_face_data(*id, |data, index| ttf_parser::Face::parse(data, index).ok().and_then(|f| f.glyph_index(c)).is_some())
                .unwrap_or(false);
            if !has {
                continue;
            }
            let mut score = (f.weight.0 as i32 - base.weight.0 as i32).unsigned_abs();
            if f.style != base.style {
                score += 10000;
            }
            if best.is_none_or(|(s, _)| score < s) {
                best = Some((score, i));
            }
        }
        best.map(|(_, i)| usvg::FontKey(i as u64))
    }

    fn load(&self, key: usvg::FontKey) -> Option<usvg::FontData> {
        self.inner.load(key)
    }
}

fn draw(c: &Case, opt: &usvg::Options, fonts: &Fonts) -> Option<Vec<u8>> {
    let resolvers = usvg::Resolvers { font: fonts, ..Default::default() };
    let tree = usvg::Tree::from_str(&c.svg, opt, &resolvers).ok()?;
    let size = tree.size();
    let mut pm = resvg::tiny_skia::Pixmap::new((size.width() * c.scale) as u32, (size.height() * c.scale) as u32)?;
    resvg::render(&tree, resvg::tiny_skia::Transform::from_scale(c.scale, c.scale), &mut pm.as_mut());
    pm.encode_png().ok()
}

fn decode(b: &[u8]) -> Option<(u32, u32, Vec<u8>)> {
    let mut d = png::Decoder::new(std::io::Cursor::new(b));
    d.set_transformations(png::Transformations::EXPAND);
    let mut r = d.read_info().ok()?;
    let mut buf = vec![0; r.output_buffer_size()?];
    let info = r.next_frame(&mut buf).ok()?;
    if info.color_type != png::ColorType::Rgba || info.bit_depth != png::BitDepth::Eight {
        return None;
    }
    buf.truncate(info.buffer_size());
    Some((info.width, info.height, buf))
}

// matches is chartcase.PNGMatches: at most 0.5% of the pixels differ by more than a quarter of a channel's range.
fn matches(got: &[u8], want: &[u8]) -> bool {
    let (Some((w1, h1, a)), Some((w2, h2, b))) = (decode(got), decode(want)) else {
        return false;
    };
    if (w1, h1) != (w2, h2) {
        return false;
    }
    let far = a.chunks(4).zip(b.chunks(4)).filter(|(p, q)| p.iter().zip(q.iter()).any(|(x, y)| x.abs_diff(*y) > 64)).count();
    far as f64 <= 0.005 * (w1 * h1) as f64
}

fn main() {
    let fonts = std::env::var("FONTS").expect("FONTS: the directory of the Gear's fonts (run.sh)");
    let cases_file: serde_json::Value = serde_json::from_str(&std::fs::read_to_string("../../tests/cases/render.json").unwrap()).unwrap();
    let refs: serde_json::Value = serde_json::from_str(&std::fs::read_to_string("../../tests/sources/vl-convert-render.json").unwrap()).unwrap();
    let mut cases = Vec::new();
    for c in cases_file["cases"].as_array().unwrap() {
        if c["valid"] != true {
            continue;
        }
        let e = refs["entries"].as_array().unwrap().iter().find(|e| e["note"] == c["note"]).expect("a reference drawing");
        cases.push(Case {
            svg: e["svg"].as_str().unwrap().to_string(),
            scale: c["params"]["scale"].as_f64().unwrap_or(1.0) as f32,
            png: base64::engine::general_purpose::STANDARD.decode(e["png"].as_str().unwrap()).unwrap(),
        });
    }
    let before = LIVE.load(Ordering::Relaxed);
    let mut db = fontdb::Database::new();
    // The font files are read onto the heap as the Gear holds them (fonts.Load), not memory-mapped as fontdb's
    // load_fonts_dir does with resvg's default features: mapped files are outside the counting allocator, so `mem`
    // would leave the fonts out (it read 8839 B).
    let mut files: Vec<_> = std::fs::read_dir(&fonts)
        .unwrap()
        .map(|e| e.unwrap().path())
        .filter(|p| p.extension().is_some_and(|x| x == "ttf" || x == "otf"))
        .collect();
    files.sort();
    for f in files {
        db.load_font_data(std::fs::read(f).unwrap());
    }
    db.set_sans_serif_family("Liberation Sans");
    db.set_serif_family("Liberation Serif");
    db.set_monospace_family("Liberation Mono");
    db.set_cursive_family("Liberation Sans");
    db.set_fantasy_family("Liberation Sans");
    let db = Arc::new(db);
    let ids = db.faces().map(|f| f.id).collect();
    let shared = db.clone();
    let fonts = Fonts { inner: usvg::FontdbResolver::new(move || shared), db, ids };
    let opt = usvg::Options::default();
    let passed = cases.iter().filter(|c| draw(c, &opt, &fonts).is_some_and(|p| matches(&p, &c.png))).count();
    let count: usize = std::env::var("GEARBENCH_COUNT").ok().and_then(|v| v.parse().ok()).unwrap_or(5);
    if std::env::var("GEARBENCH_MEM").as_deref() == Ok("1") {
        for _ in 0..3 {
            for c in &cases {
                std::hint::black_box(draw(c, &opt, &fonts));
            }
        }
        println!("mem {}", LIVE.load(Ordering::Relaxed) - before);
    }
    let n = cases.len() as u64;
    let reps: u64 = 5;
    for _ in 0..count {
        let a0 = ALLOCATED.load(Ordering::Relaxed);
        let c0 = cpu_ns();
        let t0 = Instant::now();
        for _ in 0..reps {
            for c in &cases {
                std::hint::black_box(draw(c, &opt, &fonts));
            }
        }
        let ns = t0.elapsed().as_nanos() as u64;
        let cpu = cpu_ns() - c0;
        let b = ALLOCATED.load(Ordering::Relaxed) - a0;
        println!("value {} {} {}", ns / (reps * n), cpu / (reps * n), b / (reps * n));
    }
    println!("cases {}/{}", passed, cases.len());
}
