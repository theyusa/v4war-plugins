import com.android.apksig.ApkVerifier;
import java.io.File;
import java.security.MessageDigest;
import java.util.HexFormat;

/** Verify the signed APK directly, independent of the apksigner CLI output format. */
public class VerifyPlugin {
    private static final String EXPECTED =
            "f84f9597aeb22db18d7d030df08b3a2f764b03aea3cfc55260a719fccdb3791d";

    public static void main(String[] args) throws Exception {
        var apk = new File(args[0]);
        var result = new ApkVerifier.Builder(apk).build().verify();
        if (!result.isVerified() || result.getSignerCertificates().size() != 1) {
            throw new SecurityException("Expected a valid single-signer APK: " + apk.getName());
        }
        var certificate = result.getSignerCertificates().get(0);
        var digest = MessageDigest.getInstance("SHA-256").digest(certificate.getEncoded());
        if (!EXPECTED.equals(HexFormat.of().formatHex(digest))) {
            throw new SecurityException("Unexpected signing certificate for " + apk.getName());
        }
        System.out.println("Verified release signer for " + apk.getName());
    }
}
