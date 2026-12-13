package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// SigstoreVerifier verifies a keyless Cosign blob signature against the exact
// GitHub Actions workflow identity expected for the release channel and tag.
type SigstoreVerifier struct{}

func (SigstoreVerifier) Verify(ctx context.Context, manifest, signatureBundle []byte, tag string) (string, error) {
	if len(manifest) == 0 || len(signatureBundle) == 0 || tag == "" {
		return "", fmt.Errorf("manifest, signature bundle and tag are required")
	}
	identity := expectedWorkflowIdentity(tag)
	if identity == "" {
		return "", fmt.Errorf("cannot determine trusted workflow identity for tag %q", tag)
	}
	issuer := "https://token.actions.githubusercontent.com"
	certificateIdentity, err := verify.NewShortCertificateIdentity(issuer, "", identity, "")
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(manifest)
	digest := sum[:]

	temp, err := os.CreateTemp("", "trmm-release-signature-*.json")
	if err != nil {
		return "", err
	}
	bundlePath := temp.Name()
	defer os.Remove(bundlePath)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return "", err
	}
	if _, err := temp.Write(signatureBundle); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	signed, err := bundle.LoadJSONFromPath(bundlePath)
	if err != nil {
		return "", fmt.Errorf("decode Sigstore bundle: %w", err)
	}

	opts := tuf.DefaultOptions()
	tufClient, err := tuf.New(opts)
	if err != nil {
		return "", fmt.Errorf("initialize Sigstore trusted-root client: %w", err)
	}
	trustedMaterial, err := root.GetTrustedRoot(tufClient)
	if err != nil {
		return "", fmt.Errorf("fetch Sigstore trusted root: %w", err)
	}
	verifier, err := verify.NewVerifier(
		trustedMaterial,
		verify.WithSignedCertificateTimestamps(1),
		verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1),
	)
	if err != nil {
		return "", fmt.Errorf("initialize Sigstore verifier: %w", err)
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
	}
	_, err = verifier.Verify(
		signed,
		verify.NewPolicy(
			verify.WithArtifactDigest("sha256", digest),
			verify.WithCertificateIdentity(certificateIdentity),
		),
	)
	if err != nil {
		return "", fmt.Errorf("Sigstore verification rejected manifest: %w", err)
	}
	return identity, nil
}

func expectedWorkflowIdentity(tag string) string {
	const repository = "coff33ninja/TRMM_MCP"
	if strings.Contains(tag, ".dev.") || strings.Contains(tag, "-dev.") {
		return "https://github.com/" + repository + "/.github/workflows/ci.yml@refs/heads/main"
	}
	if !strings.HasPrefix(tag, "v") || filepath.Base(tag) != tag {
		return ""
	}
	return "https://github.com/" + repository + "/.github/workflows/release.yml@refs/tags/" + tag
}
