# GitHub'dan güncelleme: tasarım

Durum: kullanıcının onayını bekliyor, 2026-12-22. Uzaktan güncellemenin (`2026-12-22-uzaktan-guncelleme-design.md`, 0.10) üstüne kurulur.

## Amaç

Öğretmen yeni sürümü elle getirmek zorunda kalmasın. Öğretmen programı her açılışta GitHub'daki son sürüme bakar, varsa sorar ya da kendiliğinden kurar. Öğrenciler 0.10'daki gibi güncellemeyi yerel ağdan öğretmenden alır.

## Hedefler

- Öğretmen programı her açılışta `https://github.com/Eren-Seyfi/derslik` deposunun son Release'ine bakar.
- Yeni sürüm varsa öğretmen penceresinde açılır pencere çıkar: **Güncelle** ve **Sonra**. **Güncelle** indirir, doğrular, kurar. Program kapanır, kurulum bitince kendiliğinden yeniden açılır.
- **Bilgi** penceresinde **Otomatik güncelleme** anahtarı. Açıkken açılır pencere çıkmaz: güncelleme açılışta indirilir ve hemen kurulur.
- Öğretmen kurulumu yönetici sorusu (UAC) çıkarmaz.
- Öğretmen yeni sürümle açılınca, indirilen dosya öğrencilere 0.10'daki gibi dağıtılır.

## Hedef olmayanlar

- Öğrencinin internete çıkması.
- Eski sürüme dönme, ön sürüm (pre-release) kanalı.
- Taşınabilir `Ogretmen.exe`'nin kendini kurması: açılır pencere yalnızca yeni sürümün çıktığını söyler ve Releases sayfasının adresini gösterir.
- 0.10 ve öncesinin GitHub'dan güncellenmesi: bu özelliği getiren 0.11 bir kez elle ya da 0.10'un dosya seçme yoluyla kurulur.

## Asla olmaması gerekenler

- Yayın anahtarıyla imzalanmamış, eski ya da aynı sürümün, geliştirme sürümü olmayan programa geliştirme dosyasının kurulması. GitHub hesabını, DNS'i veya ağı ele geçiren buna yol açamamalı (0.10'daki `release.Verify` ve `release.Check` aynen geçerli).
- Ders, yayın, kilit veya dosya gönderimi sürerken öğretmen programının kendiliğinden kapanması.
- Öğrenci verisinin, cihaz listesinin, parmak izlerinin ya da kullanıcı adlarının GitHub'a gitmesi. İstek yalnızca sürüm sorar.
- Yönetici yetkisiyle pencere açılması (mevcut kural): yeniden açılan öğretmen programı kullanıcının kendi yetkisiyle çalışır.
- İnternet olmadığında açılışın gecikmesi ya da hata penceresi çıkması.

## Yaklaşımlar

| | Kim internete çıkar | Artısı | Eksisi |
|---|---|---|---|
| **A. Yalnızca öğretmen (seçildi)** | Öğretmen programı | Öğrenciler yerel ağda kalır, tek bir yerden internet çıkışı, 0.10'daki dağıtım yeniden kullanılır | Öğretmen bilgisayarı güncellenmeden öğrenciler güncellenmez |
| B. Her bilgisayar | Öğretmen ve öğrenciler | Öğretmen açık olmasa da güncellenir | 30 bilgisayar internete çıkar; GitHub'ın kimliksiz istek sınırı (saatte 60, okulun tek IP'si) aşılır; "öğrenci yalnızca yerel ağ" kuralı tamamen gider |

Kullanıcı A'yı seçti. Kurulum zamanı için "açılışta hemen" seçildi (program kapanırken kurmak yerine).

## Kararlaştırılanlar

### Kural değişikliği

"Yalnızca yerel ağ adresleriyle bağlantı kurulur" kuralına tek istisna: öğretmen programı GitHub'a HTTPS ile sürüm sorar ve güncelleme dosyasını indirir. TLS sertifikası Windows'un olağan denetimiyle doğrulanır. İstekte depo adı ve program sürümü (User-Agent'ta) dışında bilgi yoktur. GitHub okulun IP adresini görür; bu kurulum belgesinde yazılır. Öğrenci programı hiç internete çıkmaz.

### Sürüm denetimi

- Depo adresi koda gömülüdür (`config.UpdateRepo = "Eren-Seyfi/derslik"`); başka bir depo derleyen `-ldflags -X` ile değiştirir. Boşsa denetim yapılmaz.
- `GET https://api.github.com/repos/<repo>/releases/latest`. Yanıttan yalnızca `Sinif-<sürüm>.sinifguncelleme` adlı varlık alınır; sürüm adından okunur ve indirilen dosyanın imzalı başlığıyla aynı olmalıdır.
- Yanıt en çok 1 MiB okunur; varlık boyutu `release.MaxSize`'ı aşıyorsa indirilmez.
- Denetim yeni sürüm değilse, internet yoksa ya da GitHub hata verirse sessizce biter, yalnızca loglanır. Açılışı beklemez.
- Geliştirme etiketiyle (`sinifdev`) derlenen Linux deneme programı denetim yapmaz. Windows'taki `development` kipi yapar; GitHub'daki `production` dosyası `release.Check`'e göre ona da kurulabilir.
- Taşınabilir sürüm denetler ama yalnızca haber verir.

### İndirme

- Dosya öğretmenin `teacher\guncelleme` klasörüne `chooseUpdate` ile alınır: indir, doğrula, kopyayı yeniden doğrula, eski dosyaların yerine koy. Elle seçilen dosyayla aynı yerdir; ikisinden yeni olan kalır.
- İndirme zaman aşımı: bağlantı 10 saniye, toplam 10 dakika. Yarıda kalan dosya silinir.
- GitHub varlık adresi GitHub'ın depolama sunucusuna yönlendirir. Yönlendirme yalnızca `https` adreslere izlenir, en çok 5 kez.

### Öğretmen bilgisayarına kurulum

- Kurulum, öğretmen bilgisayarına da eklenen `SinifGuncelle` görevi (SYSTEM) ile yapılır. Öğrencideki yolla aynıdır:
  1. Öğretmen programı dosyayı `teacher\gelen-guncelleme\gelen.sinifguncelleme` olarak bırakır.
  2. `schtasks /Run /TN SinifGuncelle` çalıştırır.
  3. Görev `setup.Stage` ile yönetici klasörüne kopyalar, yeniden doğrular ve `SinifKurulum.exe /S /RESULT=...` başlatır.
- `ApplyUpdate` iki rolde de çalışır; gelen klasör role göre seçilir.
- Öğretmenin sonuç dosyası, kullanıcıların yazabildiği `teacher` klasörüne değil, yalnızca yöneticinin yazabildiği `guncelleme\son-guncelleme.json`'a yazılır. Öğretmen programı onu okuyup **Bilgi**'de "Son güncelleme başarısız: …" gösterir.
- **Yeniden açma:** Kurulum öğretmen rolünde `SinifAc` adlı ikinci bir görev kaydeder. Görevin tetikleyicisi yoktur, kullanıcılar grubunda ve en düşük yetkiyle (`LeastPrivilege`) çalışır. Güncelleme bittiğinde kurulum `schtasks /Run /TN SinifAc` ile programı oturumdaki kullanıcı adına açar. Böylece SYSTEM hiçbir pencere açmaz.
  - `SinifAc` programı `--background` olmadan açar; pencere görünmelidir.
  - Kurulum `SinifAc`'ı yalnızca yeni bir `/AC` bayrağıyla çağrıldığında çalıştırır. `ApplyUpdate` bu bayrağı yalnızca öğretmen rolünde ekler. Öğrencide değişiklik yoktur.
  - Grup adına kayıtlı görev, oturumu açık her kullanıcı için çalışabilir. Öğretmen bilgisayarında iki oturum birden açıksa program ikisinde de açılabilir; bu bilinen sınır olarak yazılır.
- Elle seçilen dosyadaki **Bu bilgisayarı güncelle** de bu yolu kullanır; UAC sorusu kalkar. Görev yoksa (eski kurulum) bugünkü UAC yolu yedek olarak kalır.

### Açılır pencere ve otomatik güncelleme

- Açılır pencere, öğretmen penceresinin içinde bir iletişim kutusudur.
  - Başlık: "Yeni sürüm var: {v}". Metin: "Program kapanıp yeni sürümle yeniden açılacak. Öğrenciler bağlandıklarında kendiliğinden güncellenir."
  - Düğmeler: **Sonra**, **Güncelle**.
  - Giriş ekranındayken de çıkar. Kurulum parolayı gerektirmez.
- **Güncelle** indirme sürerken yüzdeyi gösterir, sonra kurar. Hata olursa nedenini pencerede gösterir.
- **Sonra** o açılış için pencereyi kapatır. **Bilgi**'de "Yeni sürüm var: {v}" ve **Güncelle** düğmesi kalır.
- **Otomatik güncelleme** anahtarı **Bilgi** penceresindedir ve başlangıçta kapalıdır. Ayar bilgisayar başınadır: `teacher\ayarlar.json`'da `autoUpdate`. Bu klasörü her kullanıcı değiştirebilir; anahtarı açmak yalnızca imzalı daha yeni sürümün kurulmasını sağlar.
- Anahtar açıkken: açılışta yeni sürüm bulunursa pencere çıkmadan indirilir ve hemen kurulur. Kısa bir şerit "Güncelleniyor, program yeniden açılacak" der.
- Ders, yayın, kilit veya dosya gönderimi sürerken kurulum başlamaz. Açılışta bunlar olmadığı için pratikte hep kurulur. Ders o arada başlatıldıysa kurulum bir sonraki açılışa kalır.

### Yayınlama

- Yeni komut `make yayinla`:
  1. `make guncelleme` ile dosyayı üretir. `BUILD_MODE=production` değilse durur.
  2. `gh release create v<sürüm>` ile `Sinif-<sürüm>.sinifguncelleme`'yi ve WebView2'siz `SinifKurulum.exe`'yi yükler.
  3. Etiket zaten varsa durur.
- Release notu `docs/superpowers/specs/<sürüm>-notlar.md`'den değil, komuta verilen kısa metinden gelir (`NOT="..."`).

### Sürüm

Bu özellik 0.11.0 olur. 0.10'dan 0.11'e geçiş için 0.11 dosyası bir kez elle seçilir (0.10'un **Güncelleme dosyası seç…** yolu); sonrası GitHub'dan gelir.

## Uygulayana kalanlar

- HTTP istemcisinin ayrıntıları; test için GitHub yerine `httptest` sunucusu verilebilmesi (`ServerConfig.UpdateSource` gibi).
- Açılır pencerenin ve şeridin görünüşü, mevcut `Dialog` ve renklerle.
- `SinifAc` görevinin XML ayrıntıları (öğrenci görevinin `Principal`'ı örnek alınır) ve kaldırmada silinmesi.
- İndirme yüzdesinin olayla bildirilmesi.

## Test

- Sürüm denetimi: sahte sunucuyla yeni sürüm, aynı sürüm, varlık yok, yanlış adlı varlık, çok büyük varlık, bozuk JSON, sunucu hatası, zaman aşımı.
- İndirme: imzasız, başka anahtar, adı ile başlığı farklı sürüm, yarıda kesilen dosya → hiçbiri saklanmaz.
- Otomatik kip: açılışta indirip kurma isteği; ders sürerken istememe.
- Kurulum: öğretmen rolünde `ApplyUpdate` yolları, `SinifAc` görev XML'i, `/RESULT` yolunun role göre seçilmesi.
- Arayüz: pencere metinleri ve anahtarın kaydı.
- Gerçek Windows'ta: SYSTEM görevinin öğretmeni kurması, `SinifAc` ile programın kullanıcı adına yeniden açılması, okul güvenlik duvarı ya da vekil sunucu (proxy) arkasında GitHub'a erişim.
