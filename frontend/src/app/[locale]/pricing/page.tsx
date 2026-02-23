"use client";
import { Logo } from "@/components/Logo";

import { Button } from "@/components/ui/button";
import { Check, ShieldAlert } from "lucide-react";
import { Link, useRouter } from "@/i18n/routing";
import { useEffect, useState, useRef } from "react";
import { QRCodeSVG } from 'qrcode.react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

export default function PricingPage() {
    const router = useRouter();
    const [loading, setLoading] = useState(false);
    const [plan, setPlan] = useState("free");

    const [checkoutOpen, setCheckoutOpen] = useState(false);
    const [qrCodeData, setQrCodeData] = useState("");
    const [paymentMethod, setPaymentMethod] = useState("stripe");
    const [billingCycle, setBillingCycle] = useState("monthly");
    const [alipayTradeNo, setAlipayTradeNo] = useState("");
    const pollInterval = useRef<NodeJS.Timeout | null>(null);

    useEffect(() => {
        return () => {
            if (pollInterval.current) clearInterval(pollInterval.current);
        };
    }, []);

    const fetchUserProfile = async () => {
        try {
            const res = await fetch("/api/users/me");
            if (res.ok) {
                const data = await res.json();
                if (data.plan === "pro" && data.plan_status === "active") {
                    // Payment succeeded!
                    setCheckoutOpen(false);
                    alert("Payment and upgrade successful!");
                    router.push("/dashboard");
                    if (pollInterval.current) clearInterval(pollInterval.current);
                }
            } else if (res.status === 401 && checkoutOpen) {
                router.push("/login?redirect=/pricing");
            }
        } catch (err) {
            console.error(err);
        }
    };

    useEffect(() => {
        fetchUserProfile();

        const urlParams = new URLSearchParams(window.location.search);
        if (urlParams.get("checkout") === "cancel") {
            alert("Checkout canceled");
        }
    }, [router]);

    // Open checkout modal instead of immediate checkout
    const openCheckout = () => {
        setCheckoutOpen(true);
        setQrCodeData("");
    };

    const handleConfirmCheckout = async () => {
        setLoading(true);
        try {
            if (paymentMethod === "stripe") {
                // Determine Price ID (mocking it for now)
                const priceId = billingCycle === "monthly" ? "price_1Q_Mock_Pro_Monthly" : "price_1Q_Mock_Pro_Yearly";
                const res = await fetch("/api/billing/create-checkout-session", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ price_id: priceId }),
                });
                if (res.ok) {
                    const { url } = await res.json();
                    window.location.href = url;
                } else {
                    alert("Failed to create Stripe checkout session");
                }
            } else if (paymentMethod === "alipay") {
                const amount = billingCycle === "monthly" ? 2900 : 29000; // cents
                const months = billingCycle === "monthly" ? 1 : 12;
                const res = await fetch("/api/billing/checkout/alipay", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ amount, subject: "Pro Plan " + billingCycle, plan: "pro", months }),
                });
                if (res.ok) {
                    const { qr_code, trade_no } = await res.json();
                    setQrCodeData(qr_code);
                    setAlipayTradeNo(trade_no);

                    // Start polling
                    if (pollInterval.current) clearInterval(pollInterval.current);
                    pollInterval.current = setInterval(fetchUserProfile, 3000);
                } else {
                    alert("Failed to generate Alipay QR Code");
                }
            }
        } catch (err) {
            console.error(err);
        }
        setLoading(false);
    };

    return (
        <div className="container py-24 mx-auto max-w-5xl relative">
            <Link href="/" className="absolute top-8 left-8 flex items-center gap-2 font-bold text-xl">
                <Logo className="w-6 h-6 text-primary" />
                Vantage
            </Link>
            <div className="text-center mb-16 px-4">
                <h1 className="text-4xl font-extrabold tracking-tight sm:text-5xl md:text-6xl text-transparent bg-clip-text bg-gradient-to-r from-primary to-blue-500">
                    Simple, transparent pricing
                </h1>
                <p className="mt-4 text-xl text-muted-foreground max-w-2xl mx-auto">
                    Choose the plan that's right for your intelligence needs.
                </p>
            </div>

            <div className="grid md:grid-cols-3 gap-8 px-4">
                {/* Free Plan */}
                <div className="rounded-2xl border border-border/40 p-8 bg-card shadow-sm flex flex-col">
                    <h3 className="text-2xl font-bold mb-2">Free</h3>
                    <p className="text-muted-foreground mb-6">For individuals starting out.</p>
                    <div className="text-4xl font-extrabold mb-8">$0<span className="text-lg font-normal text-muted-foreground">/mo</span></div>

                    <ul className="space-y-4 mb-8 flex-1">
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> 2 Competitors tracked</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> Daily summary sync</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> Basic Diff Viewer</li>
                    </ul>

                    <Button variant="outline" className="w-full h-12" disabled>Current Plan</Button>
                </div>

                {/* Pro Plan */}
                <div className="rounded-2xl border-2 border-primary p-8 bg-card shadow-lg flex flex-col relative scale-[1.02] md:-mt-4 md:mb-4">
                    <div className="absolute top-0 right-8 -translate-y-1/2 bg-primary text-primary-foreground px-3 py-1 rounded-full text-sm font-semibold">
                        Most Popular
                    </div>
                    <h3 className="text-2xl font-bold mb-2 text-primary">Pro</h3>
                    <p className="text-muted-foreground mb-6">For growth-focused teams.</p>
                    <div className="text-4xl font-extrabold mb-8">$29<span className="text-lg font-normal text-muted-foreground">/mo</span></div>

                    <ul className="space-y-4 mb-8 flex-1">
                        <li className="flex items-center font-medium"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> 100 Competitors tracked</li>
                        <li className="flex items-center"><ShieldAlert className="text-blue-500 w-5 h-5 mr-3 shrink-0" /> Real-time Smart Alerts</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> LLM Analysis & Summarization</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> API Access</li>
                    </ul>

                    <Button onClick={openCheckout} className="w-full h-12 shadow-md">
                        Upgrade to Pro
                    </Button>
                </div>

                {/* Enterprise Plan */}
                <div className="rounded-2xl border border-border/40 p-8 bg-card shadow-sm flex flex-col">
                    <h3 className="text-2xl font-bold mb-2">Enterprise</h3>
                    <p className="text-muted-foreground mb-6">For large organizations.</p>
                    <div className="text-4xl font-extrabold mb-8">Custom<span className="text-lg font-normal text-muted-foreground"></span></div>

                    <ul className="space-y-4 mb-8 flex-1">
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> Unlimited tracking</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> Custom data sources (JoySpace)</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> SAML SSO</li>
                        <li className="flex items-center"><Check className="text-primary w-5 h-5 mr-3 shrink-0" /> Dedicated account manager</li>
                    </ul>

                    <Button asChild variant="secondary" className="w-full h-12">
                        <Link href="mailto:sales@devkit-suite.com">Contact Sales</Link>
                    </Button>
                </div>
            </div>

            {/* Checkout Modal */}
            <Dialog open={checkoutOpen} onOpenChange={setCheckoutOpen}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Complete Your Upgrade</DialogTitle>
                        <DialogDescription>
                            Select your billing cycle and payment method to continue.
                        </DialogDescription>
                    </DialogHeader>

                    {!qrCodeData ? (
                        <div className="flex flex-col gap-6 py-4">
                            <Tabs value={billingCycle} onValueChange={setBillingCycle} className="w-full">
                                <TabsList className="grid w-full grid-cols-2">
                                    <TabsTrigger value="monthly">Monthly ($29)</TabsTrigger>
                                    <TabsTrigger value="yearly">Yearly ($290)</TabsTrigger>
                                </TabsList>
                            </Tabs>

                            <div className="space-y-3">
                                <h4 className="font-medium text-sm">Payment Method</h4>
                                <div className="grid grid-cols-2 gap-4">
                                    <Button
                                        variant={paymentMethod === "stripe" ? "default" : "outline"}
                                        onClick={() => setPaymentMethod("stripe")}
                                    >
                                        Credit Card (Stripe)
                                    </Button>
                                    <Button
                                        variant={paymentMethod === "alipay" ? "default" : "outline"}
                                        onClick={() => setPaymentMethod("alipay")}
                                    >
                                        Alipay (QR Code)
                                    </Button>
                                </div>
                            </div>

                            <Button onClick={handleConfirmCheckout} disabled={loading} className="w-full mt-2">
                                {loading ? "Processing..." : paymentMethod === "stripe" ? "Proceed to Stripe" : "Generate QR Code"}
                            </Button>
                        </div>
                    ) : (
                        <div className="flex flex-col items-center justify-center py-8 gap-6 animate-in fade-in zoom-in duration-300">
                            <div className="p-4 bg-white rounded-xl shadow-sm border border-border">
                                <QRCodeSVG value={qrCodeData} size={200} />
                            </div>
                            <div className="text-center space-y-2">
                                <h3 className="font-bold text-lg">Scan to Pay with Alipay</h3>
                                <p className="text-sm text-muted-foreground max-w-[250px]">
                                    Open your Alipay app and scan this QR code. The page will automatically refresh once paid.
                                </p>
                            </div>
                            <Button variant="outline" onClick={() => setQrCodeData("")}>
                                Cancel & Go Back
                            </Button>
                        </div>
                    )}
                </DialogContent>
            </Dialog>
        </div>
    );
}
