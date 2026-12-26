# Tahtayı resimler ve PDF olarak kaydetme (kısa tasarım)

Onaylandı: 2026-12-26.

## Neden

Çok sayfalı tahtayı sayfa sayfa kaydetmek zahmetli. Öğretmen ders notunu
Sınıf kurulu olmayan cihazlarda açılabilen, yazdırılabilen bir dosya olarak
paylaşmak istiyor.

## İstenen

- Alt çubukta "Resim olarak kaydet"in yanına **Tümünü resim olarak kaydet**
  ve **PDF olarak kaydet**. "Resim olarak kaydet" aynen kalır.
- Tümünü resim: klasör seçilir; her sayfa `Tahta-<tarih>-sayfa-<n>.png`
  olur, numaralar sayfa sırasıyla aynı. Aynı adda dosya varsa programın kendi
  penceresi tek soru sorar ("3 dosya zaten var. Üzerlerine yazılsın mı?").
  Sonunda kaç sayfanın kaydedildiği söylenir.
- PDF: kaydetme penceresi, önerilen ad `Tahta-<tarih>.pdf`; her tahta sayfası
  bir PDF sayfası, 16:9, genişlik yatay A4 (842 pt).

## Yaklaşımlar

- **Kendi küçük PDF yazıcımız (seçilen).** Her sayfa PNG'den çözülür, beyaza
  oturtulur, RGB olarak zlib (FlateDecode) ile sıkıştırılıp resim nesnesi
  olur. Yeni bağımlılık yok, kayıpsız.
- Hazır PDF kütüphanesi: onay ister, yalnızca resim koyacağımız için gereksiz.
- WebView2'nin yazdırma penceresi: düğme doğrudan dosya vermez, Wails'te
  denetimi zayıf.

## Nasıl

- Arayüz her sayfayı görünmeyen bir tuvale ekranla aynı `render` ile çizer;
  önce sayfanın resimlerinin yüklenmesini bekler.
- Sayfalar Go'ya tek tek gider, büyük tahta tek çağrıda taşınmaz:
  `StartBoardExport(kind, pages)` yeri sorar ve (resimlerde) var olan dosya
  sayısını döner; `AddBoardPage(n, png)` resmi yazar ya da PDF'e ekler;
  `FinishBoardExport()` PDF'i yazar ve kaydedilen sayfa sayısını döner;
  `CancelBoardExport()` vazgeçer.
- Sınırlar: en çok 500 sayfa (tahta dosyasıyla aynı), sayfa resmi
  `maxBoardPNG`, en çok 8192x8192 piksel.

## Bilinen sınır

PDF'teki yazılar resimdir, seçilip kopyalanamaz.
