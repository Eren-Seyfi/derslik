# Uzaktan güncelleme ve bilgi sayfası: tasarım

Durum: onaylandı (yol A, öğretmen dağıtır), 2026-12-22.

## Amaç

Laboratuvardaki her bilgisayarı tek tek dolaşıp `SinifKurulum.exe` çalıştırmadan programı güncellemek. Yeni sürüm yalnızca öğretmen bilgisayarına getirilir; öğretmen programı onu yerel ağda öğrencilere dağıtır. Öğretmen ve öğrenci programında sürümü, güncel olup olmadığını ve güncelleme düğmelerini gösteren bir bilgi sayfası olur.

## Hedefler

- Öğretmen bir güncelleme dosyası seçer, önce kendi bilgisayarını, sonra öğrencileri günceller.
- Öğrenci bilgisayarında kimse yokken de güncelleme kurulur.
- İki programda bilgi sayfası: sürüm, "Güncel" ya da "Yeni sürüm var", elle güncelleme düğmesi.
- Sürümü farklı öğrenci, öğretmenle başka hiçbir şey yapamasa da güncellemeyi alabilir.

## Hedef olmayanlar

- İnternetten indirme, güncelleme sunucusu, kendiliğinden sürüm denetimi.
- Eski sürüme dönme.
- Taşınabilir sürümün kendini güncellemesi: yalnızca "yeni sürüm var" der.
- 0.9.4 ve öncesinin uzaktan güncellenmesi: bu özellik onlarda yok. Bu özelliği getiren sürüm her bilgisayara bir kez elle kurulur.

## Asla olmaması gerekenler

- Yayın anahtarıyla imzalanmamış bir programın yönetici yetkisiyle çalışması. Öğretmen anahtarı, öğretmen parolası veya ağdaki biri bunu sağlayamamalı.
- Daha eski ya da aynı sürümün "güncelleme" diye kurulması (eski, açığı olan sürüme geri döndürme).
- Geliştirme sürümünün (`BUILD_MODE=development`) yayın sürümündeki bilgisayarlara kurulması.
- Ders, yayın, kilit, tahta veya dosya gönderimi sürerken güncellemenin başlaması.
- Yönetici yetkisiyle pencere açılması (mevcut kural).

## Yaklaşımlar

| | Yeni sürüm nereden gelir | Artısı | Eksisi |
|---|---|---|---|
| **A. Öğretmen dağıtır (seçildi)** | Öğretmen dosyayı seçer, yerel ağda gönderir | İnternet gerekmez, "yalnızca yerel ağ" kuralı korunur, öğretmen zamanlamayı seçer | Öğretmen dosyayı bir kez getirmeli |
| B. İnternetten (GitHub) | Her bilgisayar kendisi indirir | Öğretmen bir şey yapmaz | Okul ağları engelleyebilir; program ilk kez internete çıkar; güncellemeyi kimin ne zaman başlattığı belirsizleşir |
| C. Ortak klasör (SMB) | Yönetici dosyayı paylaşılan klasöre koyar | Ağ kodu gerekmez | Okulda ortak klasör ve etki alanı gerekir; çoğu laboratuvarda yok |

Kullanıcı A'yı seçti.

## Tasarım

### Güncelleme dosyası ve yayın anahtarı

- Yeni dosya türü `.sinifguncelleme`: küçük bir başlık (sürüm, derleme kipi, kurulum dosyasının boyu), WebView2'siz kurulum dosyası ve sonda bir imza.
- İmza Ed25519ph'dir (Go'nun `crypto/ed25519` paketinde, SHA-512 özetiyle). Kendi kriptografimiz yok, yeni bağımlılık yok. Özet akış halinde hesaplandığı için dosya belleğe alınmaz.
- **Yayın anahtarı** öğretmen anahtarından ayrıdır, yalnızca geliştiricinin bilgisayarında durur ve repoya girmez. Yeri `.env`'deki `RELEASE_KEY` ile seçilir; varsayılanı repo dışındadır. Açık anahtar programın içine gömülür (`internal/config`).
- `make yayin-anahtari` anahtarı bir kez oluşturur ve açık anahtarı gösterir. Anahtar dosyası varsa üzerine yazmaz.
- `make guncelleme` dosyayı `bin/guncelleme/Sinif-<sürüm>.sinifguncelleme` olarak üretir. Anahtar yoksa açık bir hatayla durur; `make kurulum` anahtarsız da çalışmaya devam eder.
- **Yayın anahtarı kaybolursa** uzaktan güncelleme biter: yeni açık anahtarlı sürüm her bilgisayara bir kez elle kurulmalıdır. Bu durum README'ye ve kurulum belgesine yazılır.

Dosyayı denetleyen her yer şunlara bakar: imza, yayın sürümü olması (geliştirme sürümü olan program geliştirme dosyasını da kabul eder) ve sürümün kendisinden kesinlikle yeni olması. Sürümler `x.y.z` olarak sayısal karşılaştırılır.

### Öğretmen tarafı

- Üst çubuğa **Bilgi** düğmesi eklenir. Açılan sayfada:
  - **Bu bilgisayar:** sürüm, kurulu mu taşınabilir mi.
  - **Güncelleme dosyası:** "Dosya seç…". Seçilen dosya denetlenir; hata Türkçe ve açık söylenir ("İmza geçersiz", "Bu sürüm zaten kurulu", "Geliştirme sürümü").
  - **Bu bilgisayarı güncelle:** dosya bu bilgisayardan yeniyse görünür. Kurulum dosyası geçici klasöre çıkarılır ve UAC ile `/S` kipinde çalıştırılır. Program kapanır. Kurulum yönetici yetkisiyle çalıştığı için programı kendisi açmaz (yetkili pencere açılmaz kuralı); sayfa önceden "Kurulum bitince programı yeniden açın" der. (Uygulayıcının kararı.)
  - **Öğrenciler:** sürümlere göre sayılar ("24 güncel, 6 eski sürümde") ve **Öğrencileri güncelle** düğmesi.
- Öğretmen, öğrencilere yalnızca **kendi sürümüyle aynı** sürümü gönderir. Dosyadaki sürüm daha yeniyse sayfa önce "Bu bilgisayarı güncelle" der. Böylece güncellenen öğrenci, öğretmenle hemen yeniden konuşabilir.
- Seçilen dosya öğretmen veri klasörüne (`teacher/guncelleme/`) kopyalanır ve program her açıldığında yeniden denetlenir. Bu klasör herkesçe yazılabilir; içindeki dosyaya imza denetimi dışında güvenilmez.
- **Uyarı:** sürümü öğretmeninkinden yeni bir öğrenci bağlanırsa sayfa ve üst çubuk "Bu bilgisayar eski sürümde: 0.9.6 dosyasını seçip güncelleyin" der.
- Kartta sürüm görünür (ayrıntı penceresinde). Güncelleme sürerken kartta yüzde, bitince "Güncelleniyor…", yeniden bağlanınca yeni sürüm görünür.
- **Kendiliğinden dağıtım (kullanıcının kararı):** öğretmenin elinde kendi sürümüyle aynı, geçerli bir dosya varsa, eski sürümdeki her öğrenci bağlanır bağlanmaz güncellenir. "Öğrencileri güncelle" düğmesi o an bağlı olmayan veya başarısız olanları yeniden dener; öğrencinin "Öğretmenden güncelleme iste" düğmesi de aynı yolu kullanır. Eski sürümdeki öğrenci derse katılamadığı için ders bölünmez.
- Ders, yayın, kilit, tahta veya dosya gönderimi sürerken "Öğrencileri güncelle" kapalıdır ve nedeni yazar.
- Her gönderim ve sonucu izleme kaydına (`audit.jsonl`) yazılır.

### Bağlantı

- `Hello` değişmez; içine yalnızca isteğe bağlı alanlar eklenebilir. Güncelleme mesajları (`UpdateOffer`, parçalar, `UpdateDone`, `UpdateRequest`, `UpdateResult`) **dondurulmuş** sayılır: sonraki sürümler onları değiştirmez, yalnızca yenilerini ekler. `protocol.Version` bu değişiklikle 7 olur.
- Selamlaşmada sürüm uyuşmazsa öğretmen bugünkü gibi kapatmak yerine **yalnızca güncelleme** kipine geçer. Bu kipte güncelleme mesajları dışında hiçbir şey gönderilmez veya kabul edilmez; izleme, kontrol, kilit, yayın ve dosya yoktur. Öğretmenin dağıtacak dosyası yoksa ya da ders sürüyorsa bugünkü gibi `CloseUpdateRequired` ile kapatır; öğrenci bir süre sonra yeniden dener.
- Gönderim, dosya gönderme gibi oturumun context'iyle ve parçalar halinde yapılır; durdurmalar parçalar arasında denetlenir. Boyut tavanı 256 MB'tır; WebView2'siz kurulum dosyası şu an yaklaşık 15 MB.

### Öğrenci tarafı

- Teklifi yalnızca şu durumlarda kabul eder: kurulu sürümde olmak (taşınabilir değil), sürümün kendisinden yeni ve boyutun tavan altında olması, ve o an kilit ya da yayın olmaması.
- Dosya, kurulumun oluşturduğu `ProgramData\Sinif\student\gelen-guncelleme\` klasörüne yazılır. Bu klasöre kullanıcılar dosya ekleyebilir. Önce geçici adla ve `O_EXCL` ile yazılır, eksiksiz gelirse adı değişir.
- Öğrenci programı dosyayı kendisi de denetler, sonra **güncelleme görevini** başlatır (`schtasks /Run`). Başlatmayı yalnızca hızlandırmak için yapar; güvenlik denetimi görevdedir.
- Ekranın sağ altında "Program güncelleniyor, birkaç saniye kapanacak" bildirimi çıkar. Gizli bir şey yapılmaz.

### Güncelleme görevi (yönetici yetkili, penceresiz)

- Kurulum ikinci bir zamanlanmış görev ekler: `SinifGuncelle`. Bu görev SYSTEM olarak çalışır; kullanıcılar onu yalnızca başlatabilir, değiştiremez (mevcut `taskSDDL` gibi). Ayrıca açılışta ve 15 dakikada bir kendiliğinden çalışır, böylece yarım kalan bir güncelleme tamamlanır.
- Komut: kurulu `sinif.exe --apply-update`. Penceresizdir ve yalnızca bu işi yapar:
  1. Gelen dosyayı açar. Bağlantıysa veya tavandan büyükse siler.
  2. Dosyayı yalnızca yöneticinin yazabildiği `ProgramData\Sinif\guncelleme\`'ye **kopyalarken** özetini çıkarır. Denetlenen baytlar, çalıştırılacak baytlarla aynıdır; kullanıcı dosyayı arada değiştiremez.
  3. İmzayı, derleme kipini ve sürümün kurulu olandan yeni olduğunu denetler. Biri tutmazsa kopyayı siler, sonucu yazar ve durur.
  4. Kurulum dosyasını çıkarır ve `SinifKurulum.exe /S` ile çalıştırır. Bu, bugünkü güncellemedir: rol, kimlik ve eşleşmeler korunur, program kapatılıp yeniden açılır.
  5. Sonucu herkesin okuyabildiği `ProgramData\Sinif\student\son-guncelleme.json`'a yazar: sürüm, zaman, hata. Gelen dosyayı ve kopyayı siler.
- Öğrenci programı yeniden bağlanınca `Hello` içindeki isteğe bağlı alanla son sonucu öğretmene bildirir. Öğretmen başarısızlığı kartta gösterir.

### Öğrenci bilgi sayfası

- Simgenin menüsüne **Bilgi** eklenir. Açılan küçük pencere normal kullanıcı yetkisiyle çalışır.
- İçerik: sürüm, öğretmenin adı ve sürümü (son bağlantıdan), durum ("Güncel", "Öğretmen daha yeni sürümde", "Güncelleme indiriliyor %40", "Güncelleme kuruluyor", "Son güncelleme başarısız: …").
- **Öğretmenden güncelleme iste:** öğretmen daha yeni sürümdeyse görünür ve `UpdateRequest` gönderir. Öğretmen dosyası varsa, ders sürmüyorsa ve öğrenci eskiyse teklifi gönderir. Bu düğme öğretmenin düğmesiyle aynı yolu kullanır.
- Taşınabilir öğrencide düğme yerine şu yazar: "Bu taşınabilir sürüm kendini güncellemez. Öğretmenden yeni Ogrenci.exe dosyasını alın."

### Taşınabilir sürüm

Bilgi sayfaları sürümü ve "yeni sürüm var" uyarısını gösterir; kurulum veya görev yoktur. Taşınabilir öğretmen, sürümü kendininkiyle aynı dosyayı kurulu öğrencilere dağıtabilir.

## Sınama

- Linux: imza ve sürüm denetimi, başlık ayrıştırma, bozuk ve kesik dosyalar, eski sürüm, geliştirme kipi; e2e'de sahte bir uygulayıcıyla eski öğrencinin güncellemeyi alması ve sonra normal bağlanması, ders sürerken reddedilmesi, yalnızca-güncelleme kipinde başka mesajların reddedilmesi; arayüz testleri.
- Wine: `--apply-update`'in kopyala-denetle-çalıştır sırası (ACL'siz).
- Gerçek Windows'ta denenmesi gerekenler: görevin SYSTEM olarak başlaması, kullanıcının görevi başlatabilmesi ama değiştirememesi, standart kullanıcının sahte dosya koyamaması, güncelleme sonrası programın yeniden açılması, öğretmenin UAC ile kendini güncellemesi.

## Uygulayıcıya kalanlar

- Mesajların ve başlığın tam alanları, parça boyu.
- Bilgi sayfalarının görünüşü; mevcut ayrıntı ve dosya pencerelerinin diline uyulur.
- `CLAUDE.md`'deki "hiçbir dosya çalıştırılmaz" kuralına istisna eklenmesi: yalnızca yayın anahtarıyla imzalı, daha yeni sürüm, yalnızca güncelleme görevince.
