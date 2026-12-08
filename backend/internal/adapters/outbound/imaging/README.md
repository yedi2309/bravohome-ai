# imaging

`Processor` (`out.ImageProcessor`) genera miniaturas. Decodifica JPEG, PNG, GIF, BMP, TIFF, WebP, AVIF, HEIC y JPEG XL sin CGO. Comprueba un máximo de 10.000 px por lado y de 64 Mpx antes de decodificar, aplica la orientación EXIF (parser propio, `FuzzJPEGOrientation`) y devuelve un JPEG, o un PNG si la imagen tiene transparencia.
