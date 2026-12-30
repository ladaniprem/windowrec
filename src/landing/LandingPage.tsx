import {
	Capture,
	Community,
	Compression,
	Editing,
	Faq,
	FinalCta,
	Hero,
	MiniPlayer,
	SiteFooter,
	SiteHeader,
	Trust,
	UseCases,
} from "./sections";

export function LandingPage() {
	return (
		<>
			<a className="skip-link" href="#main">
				Skip to content
			</a>
			<SiteHeader />
			<main id="main" tabIndex={-1}>
				<Hero />
				<Trust />
				<Compression />
				<div id="features">
					<Capture />
					<Editing />
					<UseCases />
				</div>
				<Faq />
				<Community />
				<FinalCta />
				<MiniPlayer />
			</main>
			<SiteFooter />
		</>
	);
}
