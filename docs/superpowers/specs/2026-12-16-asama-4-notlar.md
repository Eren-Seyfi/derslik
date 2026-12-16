# Aşama 4: öğretmen yayını

Protokol sürümü 3, program 0.4.0. Öğretmen ve öğrenci birlikte güncellenmelidir.

## Akış

1. Öğretmen "Ekranımı yayınla" der. Ders başlamış olması gerekmez. "Dersi bitir" yayını da bitirir.
2. Bağlı herkese `broadcast_start` gider. Sonradan bağlanan veya geri gelen öğrenciye bağlanınca gider.
3. Öğretmen ekranı 8 FPS yakalanır, 1280x720 içine sığdırılır, bir kez JPEG yapılır. Aynı bayt dizisi her oturumun tek yuvalı kutusuna (`stream.Latest`) konur.
4. Her oturumun ayrı göndericisi kutudaki en yeni kareyi yollar. Yavaş öğrenci arada kare atlar, başkası beklemez.
5. Öğrencide pencere ilk kareyle tam ekran açılır ve `broadcast_showing` öğretmene bildirilir. Sayfa en az bir kare almadan "gösteriliyor" denmez.
6. Pencere `broadcast_stop`, bağlantı kopması veya 10 saniye karesizlikle gizlenir. Kareler dönerse yeniden açılır.

## Kararlar

| Konu | Seçim | Neden |
|---|---|---|
| Değişmeyen ekran | Saniyede bir aynı baytlar | 30 öğrencide ağ yükünü asıl bu düşürür |
| Öğretmen penceresi | Yakalamadan gizlenir | Izgaradaki öğrenci ekranları sınıfa gösterilmemeli |
| Yakalama hatası | Denemeye devam, arayüzde uyarı | Kilit ekranı ve UAC geçicidir |
| İzleme uyarısı | Ayrı pencere + yayın sayfasındaki şerit | Yayın penceresine tıklamak onu uyarının üstüne çıkarır |
| Yayın kaydı | Yazılamazsa yayın sürer | Yayında kimse izlenmez; izleme ve kontrol kuralı değişmedi |
| Fare imleci | `DrawIconEx` ile kareye çizilir | Ekran kopyası imleci içermez; öğrenci görüntüsünde de görünür |

## Kaba ağ yükü

Yük, sürekli değişen ekranda öğrenci sayısı x kare boyutu x 8'dir. Kare 100 KB ise 30 öğrenci yaklaşık 190 Mbit/sn eder: kablolu gigabit ağ yeterlidir, 100 Mbit veya kablosuz ağda öğrenciler kare atlar.

## Denenenler

- Otomatik: aynı baytlar, yavaş ve hiç okumayan öğrenci, geç katılma, kopma, karesizlik, yakalama hatası, hızlı başlat/durdur, izlemeyle birlikte yayın, kare yönü ve boyut sınırı.
- Elle: tarayıcıdaki öğretmen ve sanal masaüstündeki gerçek öğrenci penceresi.
- Wine: imleç çizimi ve ekran yakalama.

## Yalnızca Windows'ta görülebilecekler

Tam ekranın görev çubuğunu örtmesi, uyarının üstte kalması, öğretmen penceresinin yayından gizlenmesi, %125 ve üstü ölçek, iki monitör, ağ hızı, `Kur.cmd` ve kurulum betiği.

## İlk Windows denemesinden sonra değişenler

- **Sorun:** `--pair` penceresi açılmadı: "Microsoft Edge kendi veri dizinini okuyamaz veya üzerine yazamaz". Yönetici yetkili programda WebView2 süreci yönetici hakkını kullanamadı, veri klasörü ise yalnızca yöneticilere açıktı.
- **Çözüm:** Pencere normal öğrenci programına taşındı. Kimliği kurulum oluşturur (`--prepare`), eşleşmeyi UAC onayından sonra ayrı bir süreç yazar (`--save-pairing`). Öğretmen bu kayıt için 150 saniye bekler.
- **Ağ taraması:** Eşleşmemiş öğrenci her saniye adını ve sertifika parmak izini UDP ile yayınlar. Öğretmen "Bağlantı kur" deyince yanıt olarak isteğini yollar. Öğrenci onaylarsa kod görünür, öğretmen kodu yazar. Ret sonrası 30 saniye soru çıkmaz.
- **Neden kod kaldı:** Yalnızca onay düğmesi olsaydı aynı ağdaki biri öğretmen adıyla istek gönderip kendini eşleştirebilirdi.
