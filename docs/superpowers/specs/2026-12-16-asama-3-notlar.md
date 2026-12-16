# Aşama 3: büyütme ve kontrol

Tarih: 2026-12-16 · Durum: kodlandı, gerçek Windows'ta denenmedi

## Davranış

- Ders sürerken ızgaradaki ekrana tıklanınca o öğrenci tam çözünürlükte, hedef 15 FPS ile büyür. Aynı anda tek öğrenci büyütülür; ızgaraya dönünce 320x180, 1 FPS'ye iner.
- "Kontrol et" ile fare ve klavye öğrenciye gider. Bırakmak için düğme veya Ctrl+Shift+F12 kullanılır.
- Kontrol sırasında öğrencideki gösterge kırmızı olur ve "Öğretmen bilgisayarınızı kontrol ediyor" yazar. Bu metin ekrana gelmeden hiçbir girdi uygulanmaz.
- Kontrolün başı ve sonu `audit.jsonl` dosyasına yazılır. Kayıt yazılamazsa kontrol açılmaz. Tuşlar ve konumlar hiçbir yere yazılmaz.

## Protokol (sürüm 2)

| Mesaj | Yön | İçerik |
|---|---|---|
| `watch_view` | öğretmen → öğrenci | süren izlemenin ölçüsü ve FPS'si |
| `control_start`, `control_stop` | öğretmen → öğrenci | `controlId` |
| `control_started`, `control_stopped` | öğrenci → öğretmen | `controlId`, bitişte neden |
| `input` | öğretmen → öğrenci | `controlId`, sıralı en fazla 64 olay; boş liste "buradayım" demektir |

- Konum, birincil ekranın 0-1 oranıdır. Tuş, tarama kodudur; harfi öğrencinin klavye düzeni belirler.
- Kontrol bir izlemenin içindedir ve ondan uzun yaşayamaz.

## Basılı kalan tuşlar

Öğrenci tarafı bastığı tuş ve düğmeleri tutar ve şu durumlarda ters sırada bırakır: kontrolün, dersin, izlemenin veya bağlantının bitmesi; göstergenin kaybolması; öğretmen penceresinin odağı kaybetmesi; öğretmenden 5 saniye hiçbir şey gelmemesi. Windows o an girdi kabul etmiyorsa (UAC) 10 saniye boyunca yeniden dener.

## Sınırlar

- Yönetici yetkisiyle açılmış pencerelere Windows girdi göndermez (UIPI). UAC ve kilit ekranı kapsam dışıdır.
- Alt+Tab, Windows tuşu ve Ctrl+Alt+Del öğretmenin kendi bilgisayarında kalabilir.
- Öğrencinin fare imleci görüntüde yer almaz.
- Öğrenci programı kontrol sırasında Görev Yöneticisi'nden sonlandırılırsa basılı tuşu bırakacak kimse kalmaz; o tuşa bir kez basmak yeterlidir.
