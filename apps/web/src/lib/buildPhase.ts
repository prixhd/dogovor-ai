import { PHASE_PRODUCTION_BUILD } from "next/constants";

/** True while `next build` prerenders pages. The build runs without the API
 * (Docker build), so cached pages render with fallbacks then and get real data
 * on their first regeneration (infra/deploy.sh warms them right away). */
export const isBuildPhase = () => process.env.NEXT_PHASE === PHASE_PRODUCTION_BUILD;
