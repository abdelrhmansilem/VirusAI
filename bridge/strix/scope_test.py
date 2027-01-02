"""Tests for the bridge-side scope check (021 T018, slice 2).

Run with `python3 -m unittest scope_test` from this directory; `scope_py_test.go`
does exactly that so `go test ./...` covers them in CI.
"""

import unittest

import scope


def refusal(callable_, *args):
    try:
        callable_(*args)
    except scope.ScopeRefusal as exc:
        return exc
    raise AssertionError("no refusal")


class NormalizeHostTest(unittest.TestCase):
    def test_canonical_forms(self):
        self.assertEqual(scope.normalize_host("Lab.Example.Test"), "lab.example.test")
        self.assertEqual(scope.normalize_host("lab.example.test."), "lab.example.test")
        self.assertEqual(scope.normalize_host("  lab.example.test \n"), "lab.example.test")
        self.assertEqual(scope.normalize_host("10.0.0.1"), "10.0.0.1")
        self.assertEqual(scope.normalize_host("::1"), "::1")
        self.assertEqual(scope.normalize_host("2001:DB8::1"), "2001:db8::1")

    def test_rejections(self):
        for bad in ["", "   ", "lab example", "lab..example", ".lab.example", "lab.example..",
                    "-lab.example", "lab-.example", "lab.example/path", "lab.example?q=1",
                    "user@lab.example", "lab.example\\x", "lab\x01example", "l\u00e4b.example",
                    "a" * 64 + ".example", ("a" * 60 + ".") * 5 + "com", "10.0.0.1:443"]:
            with self.subTest(bad=bad):
                self.assertEqual(refusal(scope.normalize_host, bad).check, "host")


class NormalizeTargetTest(unittest.TestCase):
    def test_shapes(self):
        self.assertEqual(scope.normalize_target("https://lab.example.test/app?x=1"), "lab.example.test")
        self.assertEqual(scope.normalize_target("lab.example.test:8443"), "lab.example.test")
        self.assertEqual(scope.normalize_target("[2001:db8::1]:443"), "2001:db8::1")
        self.assertEqual(scope.normalize_target("lab.example.test/path"), "lab.example.test")
        self.assertEqual(scope.normalize_target("10.20.3.4"), "10.20.3.4")

    def test_empty(self):
        self.assertEqual(refusal(scope.normalize_target, "  ").check, "target")
        self.assertEqual(refusal(scope.normalize_target, "https:///nohost").check, "target")


class AllowlistTest(unittest.TestCase):
    def test_empty_list_authorizes_nothing(self):
        allow = scope.Allowlist.parse([])
        self.assertEqual(len(allow), 0)
        self.assertFalse(allow.allows("lab.example.test"))
        self.assertFalse(allow.allows("10.20.3.4"))

    def test_exact_host_and_cidr(self):
        allow = scope.Allowlist.parse(["lab.example.test", "10.20.0.0/16"])
        self.assertTrue(allow.allows("lab.example.test"))
        self.assertTrue(allow.allows("10.20.3.4"))
        self.assertFalse(allow.allows("other.example.test"))
        self.assertFalse(allow.allows("10.21.0.1"))

    def test_cidr_does_not_authorize_a_name(self):
        allow = scope.Allowlist.parse(["10.20.0.0/16"])
        self.assertFalse(allow.allows("lab.example.test"))

    def test_unhonourable_entries_refused(self):
        for bad in ["*.example.com", "lab.example.test:443", "10.20.0.0/33", "https://lab.example.test", "not a host"]:
            with self.subTest(bad=bad):
                self.assertEqual(refusal(scope.Allowlist.parse, [bad]).check, "allowlist")

    def test_zero_length_prefix_refused(self):
        # 0.0.0.0/0 is every address: an entry that describes no lab is refused
        # the way a wildcard is, so a copied list cannot open the fence.
        for bad in ["0.0.0.0/0", "::/0"]:
            with self.subTest(bad=bad):
                self.assertEqual(refusal(scope.Allowlist.parse, [bad]).check, "allowlist")

    def test_private_is_not_local(self):
        allow = scope.Allowlist.parse([])
        for addr in ["10.0.0.1", "192.168.1.1", "172.16.0.1", "127.0.0.1", "169.254.169.254", "::1", "fd00::1"]:
            with self.subTest(addr=addr):
                self.assertFalse(allow.allows(addr))
                reason = allow.refusal_reason(addr)
                self.assertIn("private or reserved", reason)

    def test_ipv4_mapped_literal_refused(self):
        # ::ffff:10.20.3.4 is 10.20.3.4, which this list covers by CIDR. The Go
        # matcher unmaps it and would accept; python keeps the mapped form and
        # refuses - the second difference written in the module docstring.
        allow = scope.Allowlist.parse(["10.20.0.0/16"])
        self.assertFalse(allow.allows("::ffff:10.20.3.4"))

    def test_private_allowed_only_when_listed(self):
        allow = scope.Allowlist.parse(["10.20.3.4"])
        self.assertTrue(allow.allows("10.20.3.4"))


class CheckTest(unittest.TestCase):
    def setUp(self):
        self.allow = scope.Allowlist.parse(["lab.example.test", "10.20.0.0/16"])
        self.targets = ["https://lab.example.test"]
        self.assertion = "lab box 10.20.0.5, authorized 2027-01-01"

    def test_in_scope_passes(self):
        self.assertIsNone(scope.check(self.targets, self.assertion, "lab-only", self.allow))

    def test_assertion_required(self):
        for value in ["", "   ", None]:
            with self.subTest(value=value):
                self.assertEqual(refusal(scope.check, self.targets, value, "lab-only", self.allow).check, "assertion")

    def test_target_required(self):
        self.assertEqual(refusal(scope.check, [], self.assertion, "lab-only", self.allow).check, "target")
        self.assertEqual(refusal(scope.check, ["  "], self.assertion, "lab-only", self.allow).check, "target")

    def test_policies(self):
        self.assertEqual(refusal(scope.check, self.targets, self.assertion, "blocked", self.allow).check, "policy")
        self.assertEqual(refusal(scope.check, self.targets, self.assertion, "proxied", self.allow).check, "policy")
        self.assertEqual(refusal(scope.check, self.targets, self.assertion, "open", self.allow).check, "policy")

    def test_off_list_refused(self):
        exc = refusal(scope.check, ["https://public.example.com"], self.assertion, "lab-only", self.allow)
        self.assertEqual(exc.check, "allowlist")
        self.assertIn("not on the lab allowlist", exc.reason)

    def test_private_off_list_refused(self):
        exc = refusal(scope.check, ["10.99.0.1"], self.assertion, "lab-only", self.allow)
        self.assertEqual(exc.check, "allowlist")
        self.assertIn("private or reserved", exc.reason)

    def test_empty_policy_refused(self):
        # The Go side fills "" with the lab-only default; the bridge has no
        # defaults of its own and refuses, which is the difference written in the
        # module docstring.
        exc = refusal(scope.check, self.targets, self.assertion, "", self.allow)
        self.assertEqual(exc.check, "policy")
        self.assertIn("unknown policy", exc.reason)

    def test_one_bad_target_is_enough(self):
        exc = refusal(scope.check, ["lab.example.test", "public.example.com"], self.assertion, "lab-only", self.allow)
        self.assertEqual(exc.check, "allowlist")


if __name__ == "__main__":
    unittest.main()
