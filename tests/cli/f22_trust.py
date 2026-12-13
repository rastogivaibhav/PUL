import sys, tempfile, unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/release"))
import trust
import cohort


class Acceptance(unittest.TestCase):
    def test_trust(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            key = trust.generate(root / "encrypted", b"disposable test phrase")
            self.assertIn(b"ENCRYPTED PRIVATE KEY", (root / "encrypted").read_bytes())
            artifact = root / "image.tar"
            artifact.write_bytes(b"original")
            pin = trust.fingerprint(key.public_key())
            expected = dict(commit="a"*40, target="linux-arm64", version="1.0.0",
                            sequence=12, workflow="controlled", sbom="b"*64)
            proof = trust.sign(key, artifact, expected)
            trust.verify(artifact, proof, expected, pin, [])
            with self.assertRaises(ValueError):
                trust.verify(artifact, dict(proof,signature="00"*64), expected, pin, [])
            for changes in (dict(sequence=11), dict(target="linux-amd64"), dict(commit="c"*40)):
                with self.assertRaises(ValueError):
                    trust.verify(artifact, proof, expected | changes, pin, [])
            for fingerprint, revoked in [(pin, [pin]), ("0"*64, [])]:
                with self.assertRaises(ValueError):
                    trust.verify(artifact, proof, expected, fingerprint, revoked)
            artifact.write_bytes(b"tampered")
            with self.assertRaises(ValueError):
                trust.verify(artifact, proof, expected, pin, [])

    def test_cohort(self):
        row = dict(consent=True, installed=True, seconds=240, repeat_day=8,
                   second=True, feedback="docs", payment_day=14, verified_pence=200)
        rows = [dict(row, slot=i) for i in range(1, 7)]
        report = cohort.report(8, 30, rows, [1])
        self.assertEqual((report["consenting"], report["repeat"], report["gbp_pence"]), (5,5,1000))
        self.assertEqual(cohort.report(8, 30, rows, [1,2]), {"suppressed": True})
        self.assertIsNone(cohort.report(8, 14, rows, [])["gbp_pence"])
        for extra in (dict(email="x"), dict(consent=False), dict(slot=2),
                      dict(seconds=-1), dict(feedback="private"), dict(verified_pence=True)):
            with self.assertRaises(ValueError):
                cohort.report(8, 30, rows[:-1]+[rows[-1] | extra], [])


if __name__ == "__main__":
    unittest.main()
