// The C ABI resvg.wasm exports to the Gear (wasm32-wasip1 reactor, resvg 0.51.0): rv_alloc and rv_free manage
// buffers in linear memory; rv_font adds a font file to the instance's font database and rv_fonts_done sets the
// generic families; rv_render draws an SVG document at a scale into a PNG that rv_result and rv_result_len give.
use std::cell::RefCell;
use std::sync::Arc;

use resvg::tiny_skia::{Pixmap, Transform};
use resvg::usvg::{self, fontdb};

thread_local! {
    static DB: RefCell<fontdb::Database> = RefCell::new(fontdb::Database::new());
    static FONTS: RefCell<Option<Fonts>> = const { RefCell::new(None) };
    static RESULT: RefCell<Vec<u8>> = const { RefCell::new(Vec::new()) };
}

#[unsafe(no_mangle)]
pub extern "C" fn rv_alloc(len: u32) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[unsafe(no_mangle)]
pub extern "C" fn rv_free(p: *mut u8, len: u32) {
    drop(unsafe { Vec::from_raw_parts(p, 0, len as usize) });
}

/// Adds the font file in the buffer (taking it over) to the font database (fontdb 0.24.0 Database::load_font_data);
/// returns the number of faces it holds.
#[unsafe(no_mangle)]
pub extern "C" fn rv_font(p: *mut u8, len: u32) -> i32 {
    let data = unsafe { Vec::from_raw_parts(p, len as usize, len as usize) };
    DB.with(|db| {
        let mut db = db.borrow_mut();
        let before = db.len();
        db.load_font_data(data);
        (db.len() - before) as i32
    })
}

/// Ends the fonts: maps the generic families to the bundled ones as fonts/fonts.go does (Liberation Sans, Serif and
/// Mono; cursive and fantasy to Sans; CSS Fonts Level 4 section 2.1.1 names the generic families) and builds usvg
/// 0.51.0's resolver. Returns the number of faces.
#[unsafe(no_mangle)]
pub extern "C" fn rv_fonts_done() -> i32 {
    let mut db = DB.with(|db| std::mem::take(&mut *db.borrow_mut()));
    db.set_sans_serif_family("Liberation Sans");
    db.set_serif_family("Liberation Serif");
    db.set_monospace_family("Liberation Mono");
    db.set_cursive_family("Liberation Sans");
    db.set_fantasy_family("Liberation Sans");
    let n = db.len() as i32;
    let db = Arc::new(db);
    let ids = db.faces().map(|f| f.id).collect();
    let shared = db.clone();
    FONTS.with(|f| *f.borrow_mut() = Some(Fonts { inner: usvg::FontdbResolver::new(move || shared), db, ids }));
    n
}

// usvg 0.51.0's FontdbResolver falls back to the first face with the character whatever its weight; the Gear takes
// the face of the nearest weight in the same style (fonts/fonts.go).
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

/// Draws the SVG document in the buffer at the scale into a PNG (resvg 0.51.0, tiny-skia 0.12.0). Returns 0, -1 when
/// the document cannot be read, -2 when the image is empty or too large for a pixmap, -3 when the PNG cannot be
/// encoded and -4 before rv_fonts_done.
#[unsafe(no_mangle)]
pub extern "C" fn rv_render(p: *const u8, len: u32, scale: f32) -> i32 {
    let doc = unsafe { std::slice::from_raw_parts(p, len as usize) };
    FONTS.with(|f| {
        let f = f.borrow();
        let Some(fonts) = f.as_ref() else {
            return -4;
        };
        let resolvers = usvg::Resolvers { font: fonts, ..Default::default() };
        let Ok(tree) = usvg::Tree::from_data(doc, &usvg::Options::default(), &resolvers) else {
            return -1;
        };
        let size = tree.size();
        let Some(mut pm) = Pixmap::new((size.width() * scale) as u32, (size.height() * scale) as u32) else {
            return -2;
        };
        resvg::render(&tree, Transform::from_scale(scale, scale), &mut pm.as_mut());
        let Ok(png) = pm.encode_png() else {
            return -3;
        };
        RESULT.with(|r| *r.borrow_mut() = png);
        0
    })
}

#[unsafe(no_mangle)]
pub extern "C" fn rv_result() -> *const u8 {
    RESULT.with(|r| r.borrow().as_ptr())
}

#[unsafe(no_mangle)]
pub extern "C" fn rv_result_len() -> u32 {
    RESULT.with(|r| r.borrow().len() as u32)
}
