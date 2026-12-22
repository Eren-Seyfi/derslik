# Bilgi penceresi ve dağıtım dosyaları: tasarım

Durum: kullanıcı yaklaşımı onayladı (2026-12-22), belge onayını bekliyor. 0.11.1'in üstüne kurulur.

## Amaç

Öğretmen, **Bilgi** penceresinde güncellemenin ne zaman yapıldığını, ne zaman kontrol edildiğini, bir sonraki kontrolün ne zaman olacağını ve yeni sürümde ne değiştiğini görsün. Hata tek yerde görünsün. Geliştirici tek komutla bütün dağıtım dosyalarını, adından ne olduğu anlaşılır biçimde alsın.

## Hedefler

- **Bilgi**'de bir hata yalnızca bir kez görünür.
- **Bilgi**'nin "Bu bilgisayar" bölümünde: son güncelleme zamanı, son kontrol zamanı, sonraki kontrol zamanı.
- Sürüm notları GitHub sürüm açıklamasından gelir; **Yeni sürüm var** penceresinde ve **Bilgi**'de görünür.
- Program açıkken GitHub her 6 saatte bir kontrol edilir.
- `make build windows` bir kerede iki taşınabilir exe ile kurulum dosyasını üretir.
- Dosya adları `Sinif-<Rol veya iş>-<sürüm>-<işletim sistemi>-<mimari>`; Linux ve macOS deneme programları da bu düzende, adlarında `deneme` ile.
- README, kurulum belgesi ve CLAUDE.md yeni adları ve komutları anlatır.

## Hedef olmayanlar

- Gerçek Linux ve macOS desteği (ekran yakalama, girdi, kurulum paketi). Bu programlar deneme olarak kalır: ekran yerine deneme görüntüsü gösterir, girdi göndermez.
- Linux ve macOS dosyalarının GitHub sürümüne konması.
- Öğrenci programının **Bilgi** penceresinde değişiklik.
- Sürüm notlarının Markdown olarak biçimlendirilmesi.

## Asla olmaması gerekenler

- Açıkken yapılan kontrolün programı kapatması. Otomatik kurulum yalnızca açılışta olur; açıkken bulunan sürüm yalnızca haber verilir.
- GitHub'dan gelen sürüm notlarının HTML olarak işlenmesi.
- Güncelleme dosyasının adının değişmesi: kurulu 0.11 programları GitHub'da tam olarak `Sinif-<sürüm>.sinifguncelleme` arar.
- Linux veya macOS deneme programının okullara dağıtılabilir gibi görünmesi.

## Yaklaşımlar

Linux ve macOS için üç yol vardı:

| | Ne olur | Bedeli |
|---|---|---|
| **A. Deneme olarak kalır (seçildi)** | Yeni adlarla, `deneme` ekiyle derlenir; GitHub'a konmaz | Küçük; bugünkü gerçekle tutarlı |
| B. Deneme olarak GitHub'a da konur | Okullar indirebilir | Çalışmayan bir programı indirme riski |
| C. Gerçek destek | Ekran yakalama, girdi, kurulum paketi | Ayrı ve büyük bir proje |

Kontrol sıklığı için: yalnızca açılışta bakmak "sonraki kontrol"ü anlamsız kılar ("bir sonraki açılışta"). Dakikalık bakmak GitHub'ın kimliksiz istek sınırına (saatte 60, okulun IP'si başına) yaklaşır. 6 saat, bütün gün açık kalan bir öğretmen bilgisayarında günde birkaç kontrol yapar.

## Kararlaştırılanlar

### Çift hata

- **Bilgi**'deki genel hata satırı (`room.error`) yalnızca "Öğrenciler" bölümünün düğmelerinden (**Güncelleme dosyası seç…**, **Öğrencileri güncelle**) gelen hatayı gösterir.
- "Bu bilgisayar" bölümünde güncelleme hatası yalnızca bir kez görünür: kurulum sürerken ya da az önce başarısız olduysa `online.error`; o yoksa, önceki bir denemenin sonucu olarak "Son güncelleme başarısız: …".
- **Yeni sürüm var** penceresinde aynı hata zaten `online.error` olarak göründüğü için `room.error` orada gösterilmez.

### Zamanlar

- **Son güncelleme:** bu bilgisayara en son ne zaman sürüm kurulduğu. Kaynak, kurulumun yazdığı sonuç dosyası: sürümü programın sürümüyle aynı ve hatasızsa onun zamanı. Yoksa programın dosyasının (`sinif.exe` ya da taşınabilir exe) değiştirilme zamanı. İkisi de yoksa satır görünmez.
- **Son kontrol:** GitHub'a son sorulduğu an, başarılı ya da başarısız. Başarısızsa yanında kısa neden: "GitHub'a ulaşılamadı".
- **Sonraki kontrol:** son kontrol + 6 saat. Kontrol kapalıysa (deneme derlemesi, depo boş) üç kontrol satırı yerine "Güncelleme kontrolü bu sürümde kapalı" yazar.
- Zamanlar mevcut `when.ts` biçimiyle: bugünse "14:32", değilse "18 Aralık 14:32".

### Kontrol aralığı

- Açılışta bir kontrol (bugünkü gibi), sonra program açık kaldıkça her 6 saatte bir.
- Açıkken bulunan yeni sürüm: **Yeni sürüm var** penceresi çıkar (otomatik kip açık olsa da). Daha önce **Sonra** dendiyse ve aynı sürümse çıkmaz; daha yeni bir sürüm bulunursa yeniden çıkar.
- İndirme veya kurulum sürerken kontrol atlanır.

### Sürüm notları

- GitHub yanıtındaki `body` alanı alınır; en çok 8 KiB, fazlası kesilir ve sonuna "…" konur.
- Düz metin olarak, satır sonları korunarak, en çok birkaç satır yükseklikte kaydırılabilir bir kutuda gösterilir.
- **Yeni sürüm var** penceresinde: yeni sürümün notları.
- **Bilgi**'de: yeni sürüm varsa onun notları ("Yeni sürümde"), program son sürümdeyse kendi notları ("Bu sürümde"). Not yoksa kutu görünmez.
- Taşınabilir sürümde de gösterilir.

### Dosya adları ve derleme

| Komut | Çıktı (`bin/` altında) |
|---|---|
| `make build windows` | `Sinif-Ogretmen-<v>-windows-amd64.exe`, `Sinif-Ogrenci-<v>-windows-amd64.exe`, `Sinif-Kurulum-<v>-windows-amd64.exe` |
| `make build linux` | `Sinif-<v>-linux-amd64-deneme` |
| `make build macos` | `Sinif-<v>-macos-arm64-deneme`, `Sinif-<v>-macos-amd64-deneme` |
| `make guncelleme` | `Sinif-<v>.sinifguncelleme` (adı değişmez) |

- `make windows` ve `make kurulum` ayrı ayrı kalır ama yeni adlarla üretir; `make build windows` ikisini birden yapar. `make check` buna göre sadeleşir.
- `make build windows` kurulum dosyasına WebView2'yi koyar (dosya varsa). `make yayinla` GitHub'a WebView2'siz kurulum dosyasını yükler; adı aynı düzende.
- `make yayinla` GitHub'a dört dosya yükler: iki taşınabilir exe, kurulum dosyası, güncelleme dosyası.
- Mimari Go'nun adlarıyla (`amd64`, `arm64`); işletim sistemi `windows`, `linux`, `macos`.
- Kurulum dosyasının içindeki `sinif.exe` ve güncelleme dosyasının içindeki `SinifKurulum.exe` adları değişmez: kurulu programlar bunlara bağlı.
- `make dev-*` komutları deneme programının yeni adını kullanır.
- Eski adlarla bırakılmış dosyalar (`bin/Ogretmen.exe` vb.) derlemede silinir.

### Belgeler

- README: dosya tablosu, komutlar, "Linux ve macOS yalnızca deneme: ekranı yakalamaz, girdi göndermez, GitHub'a konmaz".
- `docs/kurulum.md`: indirilecek dosyaların yeni adları; **Bilgi**'deki zamanlar ve notlar.
- CLAUDE.md: komut listesi ve "6 saatte bir kontrol, açıkken yalnızca haber verir" kuralı.

## Uygulayana kalanlar

- Kontrol döngüsünün yapısı (ticker, `Service` bağlamıyla biter) ve testte sürenin kısaltılması.
- `OnlineView`'e eklenecek alanların adları (örneğin `checkedAt`, `nextCheck`, `checkError`, `updatedAt`, `notes`, `notesVersion`) ve zamanların arayüze biçimi (Unix milisaniye).
- Sürüm notu kutusunun görünüşü, mevcut renklerle.
- Makefile'da ad üretiminin yeri (`NAME = Sinif-$(1)-$(VERSION)-$(2)-$(3)` gibi).

## Test

- Go: notların okunması ve kesilmesi; kontrol döngüsünün aralığı, açıkken otomatik kurmaması, indirme sürerken atlaması; son kontrol zamanının başarısız denemede de yazılması; son güncelleme zamanının sonuç dosyasından ve yedek olarak dosya zamanından gelmesi.
- Arayüz: hatanın tek yerde gösterilmesine karar veren yardımcı; **Sonra** denen sürümde pencerenin yeniden çıkmaması, daha yeni sürümde çıkması.
- Derleme: `make build windows`, `make build linux`, `make build macos` beklenen adları üretir; `make -n yayinla` dört dosyayı yükler.
- Gerçek Windows'ta: zamanların ve not kutusunun görünüşü, 6 saatlik kontrol.
