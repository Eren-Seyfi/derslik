# Sınıf Yönetim Yazılımı

Okul bilgisayar laboratuvarları için yerel ağda çalışan sınıf yönetimi. Öğretmen öğrencilerin ekranını görür, kendi ekranını yayınlar, bilgisayarları kilitler ve dosya gönderir. İnternet, sunucu veya hesap gerekmez.

Windows 10 ve 11 (64 bit) için yazılmıştır. Go, [Wails v3](https://v3.wails.io) ve Svelte 5 kullanır.

> **Durum:** 0.11.4, deneme aşamasında. Uzaktan kontrol, yayın, kurulum dosyası, kilit, dosya gönderme, beyaz tahta ve uzaktan güncelleme gerçek bir Windows laboratuvarında henüz denenmedi.

## Özellikler

| | |
|---|---|
| **Sınıf görünümü** | Bağlı öğrencilerin ekranları kartlarda canlı görünür. Karta tıklayınca ekran büyür. |
| **Uzaktan kontrol** | Öğretmen öğrencinin faresini ve klavyesini kullanır. Bu sırada öğrencinin imleci kırmızı olur. |
| **Ekran yayını** | Öğretmenin ekranı bütün öğrencilerde tam ekran açılır. Kalite ağın hızına göre kendiliğinden ayarlanır. |
| **Beyaz tahta** | Kalem, silgi, resim ekleme ve birden çok sayfa. Tahta öğrencilere canlı gösterilebilir. |
| **Kilit** | Ekranları ya da yalnızca klavye ve fareyi kilitler. |
| **Dosya gönderme** | Dosya ve klasörler bağlı bütün öğrencilerin `Belgeler\Sınıf` klasörüne gider. |
| **Kolay bağlanma** | Öğretmen ağı tarar, bilgisayarları seçer; her öğrenci kendi ekranında onaylar. Kod yazılmaz. |
| **Uzaktan güncelleme** | Öğretmen programı açılışta ve 6 saatte bir GitHub'daki yeni sürüme bakar, açılışta sorup ya da (**Otomatik güncelleme** açıksa) sormadan kurar; imzalı dosyayı elle seçmek de olur. Eski sürümdeki öğrenciler bağlanınca öğretmenden, yerel ağdan güncellenir. **Bilgi** penceresi sürümleri, son güncelleme ve kontrol zamanlarını ve sürüm notlarını gösterir. |
| **Yedek** | Cihaz listesi ve öğretmen kimliği parolayla şifreli tek dosyada saklanır. |

### Gizlilik ve güvenlik

- İzleme ve kontrol sırasında öğrencinin ekranında kapatılamayan bir uyarı görünür. Gizli izleme yoktur.
- Ekran görüntüleri diske yazılmaz. Kimin ne zaman izlendiği ve kontrol edildiği kaydedilir.
- Bağlantılar TLS 1.3 ile şifrelidir. Bilgisayarlar ad veya IP ile değil, sertifikalarının parmak iziyle tanınır.
- Yalnızca yerel ağ adresleriyle çalışır. Öğrenci bilgisayarında bağlantı noktası açılmaz.

Bilinen sınırlar [CLAUDE.md](CLAUDE.md) dosyasının sonundadır.

## Kurulum

Programı kullanmanın iki yolu vardır:

| | Kurulumlu | Kurulumsuz |
|---|---|---|
| Dosya | `Sinif-Kurulum-<sürüm>-windows-amd64.exe` (iki rol için aynı dosya) | `Sinif-Ogretmen-<sürüm>-windows-amd64.exe` ve `Sinif-Ogrenci-<sürüm>-windows-amd64.exe` |
| Yönetici hesabı | Gerekir | Gerekmez; güvenlik duvarı izni isteyebilir |
| Öğrenci programı | Oturum açılınca kendiliğinden başlar | Elle açılır |
| Uygun olduğu yer | Laboratuvarda sürekli kullanım | Deneme, kısa süreli kullanım |

Dosyalar [GitHub'daki son sürüm sayfasındadır](https://github.com/Eren-Seyfi/derslik/releases/latest).

**Kurulumlu:**

1. Öğretmen bilgisayarında kurulum dosyasını açın, **Öğretmen bilgisayarı**nı seçin ve program açılınca bir parola belirleyin.
2. Öğrenci bilgisayarlarında aynı dosyayı açıp **Öğrenci bilgisayarı**nı seçin.
3. Öğretmen programında **Ağı tara**ya basın, bilgisayarları işaretleyip **Seçilenlere bağlan** deyin.
4. Her öğrenci bilgisayarında öğretmenin adını denetleyip **Onayla**ya basın.

Dosyalar imzalı olmadığı için Windows uyarı gösterir: **Ek bilgi**, sonra **Yine de çalıştır**. İndirilen dosyanın bozulmadığını görmek için `certutil -hashfile <dosya> SHA256` çıktısını sürümdeki `SHA256SUMS` ile karşılaştırın.

Sessiz kurulum, güncelleme, disk imajı, Deep Freeze, yedek ve kaldırma için [kurulum belgesine](docs/kurulum.md) bakın.

## Geliştirme

### Gerekenler

Komutlar Linux'ta hazırlandı ve denendi.

- Go 1.27.5 veya üstü, Node.js ve npm, GNU Make
- GTK 4 ve WebKitGTK 6.0 geliştirme paketleri, bir C derleyicisi (Linux programı için)
- Wails komut satırı aracı:
  ```
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  ```
- İsteğe bağlı: Wine (Windows testleri için)

İlk deneme:

```
git clone git@github.com:Eren-Seyfi/derslik.git
cd derslik
make dev linux
```

### Komutlar

`make` yazmak bütün komutları listeler. Üç ana komut platform adı alır:

```
make build windows
make test linux windows
make dev linux
make build linux,windows,macos
```

| | `linux` | `windows` | `macos` |
|---|---|---|---|
| **`make build`** | `bin/Sinif-<sürüm>-linux-<mimari>-deneme` | `bin/` altında üç dosya: `Sinif-Ogretmen-<sürüm>-windows-amd64.exe`, `Sinif-Ogrenci-<sürüm>-windows-amd64.exe`, `Sinif-Kurulum-<sürüm>-windows-amd64.exe` | `bin/Sinif-<sürüm>-macos-arm64-deneme` ve `-amd64-deneme` (Apple ve Intel) |
| **`make test`** | Bütün testler | Kod denetimi ve Wine'da testler (yaklaşık 2,5 dakika) | Linux'ta kod denetimi ve arayüz testleri; Go testleri yalnızca Mac'te |
| **`make dev`** | Derler, öğretmen ve öğrenciyi birlikte açar | `bin/gelistirme/` altına derler; Windows'ta açılır | Linux'ta yalnızca derler; Mac'te açar |

Platform yazılmazsa `make build` Windows dosyalarını derler, `make test` bu bilgisayarın testlerini ve Windows kod denetimini çalıştırır, `make dev` deneme programını açmadan derler.

**Linux ve macOS programları yalnızca deneme içindir.** Gerçek ekran yerine hareketli bir desen gösterir, klavye ve fareye dokunmazlar, GitHub'a konmazlar. macOS programı henüz hiçbir Mac'te açılmadı.

Diğer komutlar:

| Komut | Yaptığı |
|---|---|
| `make windows` | Yalnızca iki taşınabilir dosya |
| `make kurulum` | Yalnızca kurulum dosyası |
| `make check` | `make test` ve `make build windows` |
| `make yayin-anahtari` | Güncellemeleri imzalayan anahtarı bir kez oluşturur (`~/.config/sinif/yayin-anahtari`, açık yarısı `build/yayin.pub`). Anahtarı yedekleyin, repoya koymayın. |
| `make update` | `bin/update/` altına GitHub'a yüklenecek her şey, [Wails updater](https://wails.io/guides/updater/) standardında: WebView2'siz kurulum, iki taşınabilir dosya, imzalı güncelleme dosyası `Sinif-<sürüm>.sinifguncelleme`, `SHA256SUMS` ve yayın anahtarıyla imzalı `manifest.json` (Wails Update Manifest). Sonunda `sha256sum -c` ve `wails3 updater verify` ile denetler. Güncelleme dosyasının adı kurulu programlara gömülü olduğu için değişmez. |
| `make yayinla NOT="…"` | `make update`'in ürettiği her şeyi GitHub Release yapar (`production`, `gh` gerekir). `NOT` sürüm notudur; öğretmen programlarında görünür. |
| `make dev-teacher` | Derlenmiş deneme programını öğretmen olarak açar |
| `make dev-student PC=pc2` | Öğrenci olarak açar; her `PC` adı ayrı bir bilgisayar gibi davranır |
| `make dev-pair PC=pc2` | Öğrencinin eşleştirme penceresini açar |

Deneme verileri `.devdata/` klasöründedir; baştan başlamak için silinebilir.

WebView2'si olmayan bilgisayarlara internetsiz kurulum için Microsoft'un "Evergreen Standalone Installer x64" dosyasını `build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe` olarak koyun. Dosya yoksa `make build windows` ve `make kurulum` uyarır.

### `.env`

Windows programlarının hangi kipte derleneceğini belirler. Dosya repoya girmez; örnekten oluşturun:

```
cp .env.example .env
```

| `BUILD_MODE` | Sonuç |
|---|---|
| `production` | Okullara dağıtılan sürüm. `.env` yoksa da bu kullanılır. |
| `development` | Deneme sürümü. Öğrenci simgesinin sağ tık menüsünde **Kapat** çıkar; öğretmen programı `gelistirme` parolasını kendisi girer. |

Ayar değişince programları yeniden derleyin. Tek seferlik seçim için değeri komuta yazın:

```
make build windows BUILD_MODE=production
```

`make dev windows` bu ayara bakmaz, hep `development` kullanır.

> **`development` sürümünü okullara dağıtmayın.** Parolası herkesçe bilinir. Bu sürümle oluşturulan öğretmen kimliğini de gerçek sınıfta kullanmayın.

### Klasörler

| | |
|---|---|
| `internal/teacher`, `internal/student` | Öğretmen ve öğrenci programının işleyişi |
| `internal/shell` | Pencereler, simge, Wails bağlantısı |
| `internal/identity`, `internal/transport`, `internal/discovery` | Kimlik, şifreli bağlantı, ağda bulma |
| `internal/capture`, `internal/input`, `internal/cursor` | Ekran, klavye ve fare |
| `internal/e2e` | Öğretmen ve öğrenciyi birlikte çalıştıran testler |
| `frontend` | Svelte arayüzü |
| `cmd/setup` | Kurulum programı |
| `docs` | Kurulum belgesi ve tasarım notları |

Kurallar ve alınan kararlar [CLAUDE.md](CLAUDE.md) dosyasındadır.
