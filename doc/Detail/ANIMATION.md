# Animation and motion design

This is the standalone motion guide for HabitReserve. It contains design principles, practical recipes, timing references, implementation rules, and review checks. The general recipes below are optional design guidance; the HabitReserve motion contract later in this file defines site behavior when the two differ.

## Purpose and planning

Motion should communicate feedback, explain a relationship, guide attention, or express a consistent personality. Start with the intended feeling and the user's task before choosing an effect. Frequently repeated interactions should stay fast and subtle enough to remain comfortable on the hundredth viewing.

The guide organizes motion around three pillars:

- **Emotional intent:** decide whether the interaction should feel calm, confident, urgent, playful, or celebratory.
- **Visual narrative:** establish context, perform the main action, and settle into a clear final state. Longer sequences can separate anticipation, action, reaction, and resolution; immediate feedback can skip anticipation and reaction.
- **Motion craft:** use suitable timing, easing, paths, and supporting reactions to make movement feel deliberate.

Plan the purpose, audience, context, personality, primary property, timing, easing, focal element, and attention budget in that order. Use the fewest animated properties needed; one primary property plus one supporting property is a useful starting point.

## Motion personality

Choose one dominant personality and keep its easing, duration palette, and entrance style consistent. The guide defaults to Corporate for UI and Playful for illustrations.

| Personality | Typical duration | Signature ease and entrance | Overshoot |
|---|---|---|---|
| Playful | 150–300 ms | Ease-out-back; bounce up along a curved path | 10–20% |
| Premium | 350–600 ms | cubic-bezier(0.4, 0, 0.2, 1); subtle fade and scale from about 98% | None |
| Corporate | 200–400 ms | cubic-bezier(0.2, 0, 0, 1); direct short slide and fade | 0–3% |
| Energetic | 100–250 ms | Ease-out-expo; quick edge entrance and decisive settle | 15–30% |

Define a signature easing curve, three durations (quick, standard, slow), and one recognizable entrance pattern. Stronger expressions can be reserved for occasional moments such as success feedback. Calm favors gentle curves; urgency favors short, direct movement; delight favors arcs and restrained bounce.

| Intended feeling | Motion direction and timing |
|---|---|
| Calm or trust | Smooth, predictable curves; roughly 300–1,000 ms depending on size and task. |
| Confidence | Direct, decisive path; about 200–400 ms. |
| Urgency | Short, sharp, mostly straight response; about 100–200 ms. |
| Joy or playfulness | Upward arcs and a controlled bounce; about 200–400 ms. |
| Surprise | Sudden outward expansion with a quick settle; about 150–300 ms. |
| Elegance | Controlled, smooth travel without overshoot; about 400–700 ms. |
| Weight or sadness | Slower downward movement; about 600–1,200 ms, used only when the context calls for it. |

## Properties, timing, and easing

Position explains direction and relationships; scale suggests emphasis or proximity; opacity indicates appearance or disappearance; rotation can communicate transformation or ongoing activity. Color supports state feedback. Combine opacity with position or scale for important transitions when motion is appropriate, subject to reduced-motion needs and product rules.

| Interaction | General duration range |
|---|---|
| Tooltip or micro-feedback | 80–120 ms |
| Button or toggle | 120–180 ms |
| Icon transition | 150–250 ms |
| Card entrance or exit | 200–350 ms |
| Modal or dialog | 300–400 ms |
| Page transition | 400–600 ms |
| Dramatic reveal | 600–1,200 ms |

These are starting points, adjusted for distance, visual weight, context, and repetition. Entrances generally last longer than exits; the guide suggests exits at about 65–75% of the paired entrance duration. Hover feedback should feel immediate, and press feedback should begin promptly.

- Use **ease-out** for entrances: a fast start followed by a gentle landing.
- Use **ease-in** for exits: a gentle start followed by a quick departure.
- Use **ease-in-out** for movement between visible states.
- Use **sine-based easing** for smooth, repeating ambient movement.
- Reserve **linear motion** for steady rotation or progress where constant speed is intentional.

Prefer transforms and opacity for performance. Layout dimensions, margins, and padding can trigger layout work; shadows and filters can be expensive. Keep spring bounce and overshoot consistent with the element's implied weight and the chosen personality.

## Choreography and visual hierarchy

Give each moment one clear focal action. Three possible layers are primary motion that carries the action, secondary motion that supports it, and ambient motion that adds subdued background activity. Suggested amplitudes are 30–50% of the primary action for secondary motion and 10–20% for ambient motion. These are general creative techniques; HabitReserve does not require decorative layers.

Use consistent origins and directions for related elements. Follow-through lets supporting elements react or settle slightly later, often by 50–150 ms. Stagger lists in reading order, reverse the order for departures, or use center-out and wave patterns where they explain the content. Leave room for the sequence to settle.

Two “one-third” heuristics limit long uninterrupted travel and competing movement: break travel beyond one-third of the screen with an intermediate keyframe, and avoid animating more than roughly one-third of a group at once. Treat these as attention-management guidelines.

Typical stagger intervals are 20–40 ms for small cascades and 50–100 ms for cards or panels. Keep cumulative stagger delay below 500 ms; this is the guide's stricter checklist limit even though one dramatic-pattern table allows a larger budget. Account separately for each element's duration when estimating when the whole sequence finishes.

The adapted Disney principles emphasize anticipation, staging, follow-through, overlapping action, easing, arcs, consistent proportions, and appropriate exaggeration. Squash, stretch, and bounce suit expressive illustrations more than restrained interfaces. Every sequence should resolve to a readable, stable state.

## Pattern families

- **Entrance and exit:** short slide-and-fade or scale-and-fade transitions; masks for deliberate reveals; faster dismissals; directional continuity between related views.
- **State and feedback:** a small press response, coordinated toggle movement, a success checkmark, a brief error indication, and visible loading or progress feedback. Keep text, icons, and state cues meaningful without animation.
- **Multiple elements:** ordered list and grid reveals, coordinated dialog content, tab transitions, accordion changes, and drag-and-drop settling. Related elements share an easing family and a clear trigger.
- **Ambient and continuous:** slow breathing, floating, gradients, parallax, rotation, shimmer, or particles. Keep these weaker than the main action and limit their density. They are optional creative examples, not HabitReserve defaults.

### Choosing a property

| Goal | Primary motion | Supporting cue | Usually avoid |
|---|---|---|---|
| Entrance or exit | Directional position | Opacity | Unrelated rotation |
| Button press or selection | Small scale change | Color | Moving the control away from the pointer |
| Success | Scale or checkmark draw | Positive color and text | Large unrelated travel |
| Error | Brief horizontal movement | Error color and message | Playful bounce |
| Loading | Rotation or progress | Status text | Motion as the only status signal |
| Toggle | Thumb position | Track color | Unrelated rotation |
| Deletion | Small scale and opacity reduction | Gap closes after removal | Growth |

Upward travel suggests growth; downward suggests settling. Rightward often reads as forward, leftward as back. Moving toward the center focuses attention; moving outward distributes or releases it. Scale up emphasizes or brings something closer, while scale down deprioritizes or dismisses it. Small rotations suggest adjustment, quarter turns transformation, and continuous rotation an ongoing process. Color can reinforce success, error, active, and disabled states, but text and shape must carry the actual meaning.

### Timing and curve reference

Distance can justify a longer duration: rough multipliers are 0.8× at 50 px, 1× at 100 px, 1.3× at 200 px, 1.5× at 300 px, and 1.6× at 400 px. Full-screen moves may need 1.8–2×, though the HabitReserve site avoids large routine moves. These are starting points, not a rule to animate farther just because more time is available.

| Need | Suggested curve or response |
|---|---|
| General on-screen UI movement | cubic-bezier(0.2, 0, 0, 1) |
| Emphasized entrance | cubic-bezier(0.05, 0.7, 0.1, 1) |
| Accelerating exit | cubic-bezier(0.3, 0, 1, 1) |
| Gentle controlled movement | cubic-bezier(0.4, 0, 0.2, 1) |
| Playful settling | cubic-bezier(0.175, 0.885, 0.32, 1.275) |
| Dramatic elastic snap | cubic-bezier(0.68, -0.55, 0.265, 1.55) |

Rough spring tuning examples: a standard spring uses stiffness 250–350 and damping 18–24; a bouncy spring uses stiffness 150–250 and damping 10–15; a gentler spring uses stiffness 100–150 and damping 20–25. Actual parameter meanings depend on the animation library. Heavy or rigid objects should settle with little or no overshoot; elastic ones may overshoot more. For feedback, aim for 2–5% overshoot; for success, 5–10%; for celebration, 15–25%; for error or a premium treatment, none.

The guide's quick/standard/slow duration palettes are: Playful 150/250/400 ms, Premium 350/500/800 ms, Corporate 200/300/450 ms, and Energetic 100/180/300 ms. Very short interactions may skip anticipation entirely. A larger action can devote roughly 10–20% to anticipation, 30–50% to action, 10–20% to a supporting reaction, and 20–30% to resolution. These proportions are optional; never make basic controls wait for a theatrical sequence.

### Disney principles adapted to interfaces

Use these as a vocabulary for deliberate movement, selecting only what improves the interaction:

1. **Squash and stretch:** a playful object compresses and recovers on impact while preserving its apparent volume. Avoid on restrained product UI.
2. **Anticipation:** a brief 100–200 ms wind-up opposite the action can prepare a large motion. Skip for fast button feedback.
3. **Staging:** give one focal element a clear moment; reduce competing motion around it.
4. **Pose to pose or straight ahead:** plan interface state transitions with defined key states; reserve freer progression for particles or ambient effects.
5. **Follow-through and overlap:** supporting parts start or settle 50–150 ms after the main action rather than moving in lockstep.
6. **Slow in and slow out:** select easing that matches arrival, departure, or a visible state change; keep constant speed for genuine continuous progress.
7. **Arcs:** curved paths feel organic; direct paths can deliberately feel mechanical. A subtle midpoint offset can soften a large illustration move.
8. **Secondary action:** a related icon or object may react with lower amplitude, without competing with the main message.
9. **Timing:** a lightweight tooltip responds faster than a large panel; entrance usually deserves more time than exit.
10. **Exaggeration:** bounce and overshoot can communicate delight but should match brand tone and event importance.
11. **Solid drawing:** preserve proportions and a consistent implied light source through every keyframe.
12. **Appeal:** smooth, consistent movement should remain understandable and pleasant after repeated use.

### Practical recipes from the general guide

These examples illustrate the ranges above. Apply the later HabitReserve contract to the actual public site.

| Pattern | Suggested sequence |
|---|---|
| Slide entrance | Translate 20–40 px toward rest while fading in, ease-out over 200–350 ms. A scale entrance may start at 85–95% over 250–400 ms. |
| Exit | Slide 20–40 px or shrink to about 85–95% while fading out, ease-in over 150–250 ms. Keep it shorter than the entrance. |
| Button press | Scale down slightly on press, then return to 100%; Corporate uses about 0.97 for 60 ms and a 100 ms return. |
| Toggle | Move the thumb and change track color together over 120–180 ms; keep the final state explicit. |
| Success | Pop a compact container into place, draw a checkmark after about 100 ms, then settle. Total example: 400–500 ms. |
| Error | Give a short, decreasing horizontal shake of 2–3 cycles over 300–400 ms, pair it with visible text, and restore its starting position. |
| Validation | Show the error message and affected field together; move focus or scroll to the first error when appropriate. |
| Loading | A spinner may turn steadily in 1–1.5 seconds per revolution; a skeleton sweep takes about 1.5–2 seconds. Both need reduced-motion and text alternatives. |
| Notification | Enter from the relevant edge over about 250 ms, then dismiss toward that edge more quickly. |
| Ordered list | Enter in reading order with about 40–60 ms between starts and a total delay below 500 ms. |
| Modal | Reveal the backdrop and panel promptly, then content in reading order. Make focus, Escape, and closing usable immediately. |
| Ambient pulse | If appropriate elsewhere, limit scale to about 0.98–1.02 with a 2–4 second smooth cycle. |

For multi-element work, use one spatial origin and easing family. Sequential order fits lists, center-out can suit a focal scene, and reverse order can suit exits. A micro cascade has 20–40 ms gaps; a standard card sequence 50–100 ms. Start related reactions close together, but allow their arrivals to differ. A scene may use setup, main action, and resolution with a brief 100–200 ms still period afterward. In everyday UI, shorter sequences and fewer moving elements usually read more clearly.

## Accessibility, performance, and review

Adapt motion to screen size, input method, task urgency, and viewing frequency. Small screens call for shorter travel and simpler sequences. Avoid large zooms, strong parallax, and rapid direction changes without an accessible alternative.

Honor `prefers-reduced-motion`: remove nonessential spatial movement, springs, and automatic loops. The generic guide permits simple fades or immediate updates; HabitReserve's stricter rules skip nonessential motion and preserve immediate content, focus, and state changes. Essential information must remain understandable without motion or color alone.

Use transforms and opacity, limit simultaneous work, and verify actual frame performance. Target 60 fps and fewer than 20 animated elements per viewport. Even when animating only transforms and opacity, the number of elements is constrained by the actual device and page. Provide pause controls for prolonged animation where applicable.

Review at normal speed, with reduced motion, and after repeated interactions. Check that the purpose is clear, the focal element is obvious, the ending is stable, and the effect remains comfortable with repetition. Robotic motion usually needs better easing or sequencing; slow motion needs shorter duration or stagger; distracting motion needs fewer moving elements or smaller amplitude; dropped frames call for simpler properties and less simultaneous work.

### Adaptation and performance budgets

| Context | Useful adjustment |
|---|---|
| Small touch screen | Reduce duration to roughly 0.8× desktop, animate at most one or two properties, shorten stagger by about 30%, and avoid parallax. Touch response should feel immediate. |
| Desktop | Hover states and multi-column sequencing are available, but keyboard and touch users still need equivalent state cues. |
| Dark interface | Bright movement appears stronger against a dark canvas; reduce decorative intensity by roughly 10–20% and avoid white flashes. |
| Task-focused or often-seen flow | Favor short, predictable responses with low motion density. |
| Exploratory or one-time illustration | More staging or character can be justified if it stays accessible and subordinate to the content. |

Transforms and opacity are usually cheapest; color changes and clipping may require paint; width, height, margin, and padding can force layout; shadows, rounded corners, and filters may be costly. Limit moving elements and use `will-change` sparingly. Staggering can spread work, but it does not excuse a long wait. Continuous ambient motion should be especially restrained, paused or removed for reduced motion, and never applied to important text.

### Troubleshooting and final checks

| Symptom | First things to check |
|---|---|
| Robotic | Replace linear spatial movement with directional easing; vary starts and stops; consider a small arc only when the object should feel organic. |
| Too slow | Shorten duration, anticipation, or cumulative stagger; use ease-out for arrivals and shorten a long spring settle. |
| Too abrupt | Add a clear landing or a brief 50–100 ms settle; large movement may need a short anticipation phase. |
| Flat | Clarify the focal action and add a small related reaction if it supports comprehension. Decorative effects are optional. |
| Distracting | Reduce displacement, simultaneous elements, overshoot, ambient intensity, and competing focal points. |
| Inconsistent | Reuse the same duration palette, easing family, origin, and trigger for the same interaction type. |
| Dropped frames | Prefer transform and opacity, remove expensive paint or layout animation, and reduce element count. |

Before delivery, confirm the movement has a purpose and a stable end state; timing matches element size and importance; entrance and exit directions make sense; critical information is visible without motion; reduced-motion and narrow-screen behavior work; keyboard and touch controls stay usable; repeated or interrupted actions do not stack effects; and the effect remains comfortable after many views.

## HabitReserve Alpine motion contract

### Runtime and ownership

The public and admin frontends remain plain HTML, CSS, and JavaScript with no build step. Both services serve a pinned, self-hosted Alpine CSP build. Register named `Alpine.data()` components before the Alpine bundle runs. Alpine owns interactive state and triggers; CSS draws the transitions and keyframes. Do not add a separate animation runtime, inline scripts, `unsafe-eval`, or an unpinned CDN dependency. Keep public and admin assets on their separate origins and routes.

The public `alpine-ui.js` registers `interactionMotion`, `accountMenu`, `timerUi`, and `publicDialog`, and stores shared feedback in Alpine. The admin `alpine-admin.js` registers `adminShell`, `adminDialog`, and `adminLogin`. Feature scripts keep network and persistence work; they pass presentation state into Alpine components or call the Alpine feedback store after authoritative actions. Avoid letting both imperative DOM writes and Alpine bindings own the same runtime state.

### Visual language

Use the near-black canvas, hairline borders, white text, restrained accent colors, and pill controls in `DESIGN.txt`. Animation should show direction and completion instead of giving every element the same fade. Each effect has one clear trigger and settles promptly. The shared public stylesheet is `alpine-motion.css`; the private stylesheet is `alpine-admin.css`.

| Trigger | Alpine state or event | Visual response |
|---|---|---|
| First page view | Alpine startup once | Heading rises through a short reveal; up to four visible content groups follow in a stagger. The home timer card is one primary group. Do not replay on refresh, auth hydration, resize, or SSE reconnect. |
| User-requested list change | `feedback.revealItems()` after DOM insertion | Up to twelve visible new records enter from the side, thirty milliseconds apart. Background pushes and unchanged records stay still. |
| Timer tick | `timerUi.renderTimer()` receives a changed balance or activity time | Only changed numerals roll, upward for earning and elapsed time, downward for spending. Colons ease between two brightness levels once per visible tick. The displayed value updates immediately; animation does not control timekeeping. |
| Confirmed timer mode change | `timerUi.renderTimer()` after the server confirms a distinct mode, or immediately for a guest action | The mode indicator lifts into place, its dot sends a single accent ring, and a short line traces beneath the mode label. Optimistic previews and rejected actions do not trigger mode feedback. |
| Account menu or dialog | `x-show` and Alpine transition classes | The account menu opens from the top-right with a short fade and scale; dialogs reveal the backdrop and panel while focus and Escape remain immediate. Closing can be interrupted safely. |
| Hover, focus, and press | Alpine `interactionMotion` or `adminShell` applies interaction state | Controls lift at most two pixels, while CSS retains clear color, border, pressed, and focus-visible cues. Keyboard and touch use the same active state language. |
| Notification | `feedback.showNotification()` | A short opacity response; text and live-region updates do not wait for motion. |

### Accessibility and resilience

- Resting content remains visible before JavaScript or if an animation fails. Use `x-cloak` only for content that should start hidden, such as a closed menu or dialog.
- Match `prefers-reduced-motion` before each feedback trigger and cancel active effects when the preference changes or the page backgrounds. CSS disables all nonessential transitions and keyframes under that preference.
- Digit motion is short and limited to changed numerals. Do not use a continuous glow, move the entire desktop sidebar, blur body text, or tie an API action to animation completion. Reduced motion and backgrounded pages update numerals without rolling.
- Keep dialog focus, Escape, click outside, disabled states, and ARIA state independent of animation. Admin permissions and destructive-action checks remain server-enforced.
- Check normal and reduced motion, keyboard and touch, narrow screens, repeated actions, and reconnection. Run the focused Alpine and feature tests plus the relevant Go handler checks.

Alpine's CSP build preserves the current strict script policy. Its `x-transition` works with `x-show` for visibility changes; component methods and the Alpine feedback store trigger the other CSS animations. Keep those methods small and keep complex expressions out of HTML attributes.
