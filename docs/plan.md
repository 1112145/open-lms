# Feature plan

Goal: a self-hosted LMS for internal staff training that can replace TalentLMS for everyday use. The feature list is compared against the [TalentLMS feature list from July 2026](https://www.talentlms.com/wp-content/uploads/documents/NEW-BRANDING-Features-202607-2.pdf).

## Roadmap

Each phase ends with a release people can use. The order follows the needs of internal training, so selling courses is out of scope.

| Phase | Result | Done when |
|---|---|---|
| 0. Foundation | Project skeleton, sign-in, permissions, CI, Docker Compose deployment | The speed targets in [technology.md](technology.md) are met and CI checks them |
| 1. First usable release | Create courses, assign them, take them, sit quizzes, see who has finished | One department runs a real course from start to finish without Excel |
| 2. Compliance and automation | Learning paths, expiring certificates, reminders, SCORM, SSO, scheduled reports | Mandatory yearly courses are assigned, chased and reassigned automatically |
| 3. Larger organisations | Branches, live sessions, gamification, discussions, public API | Several subsidiaries share one system with separate data |
| 4. AI and extensions | AI course authoring, AI tutor, skills framework, mobile apps | Items are picked one by one from feedback after phase 3 |

## Implementation and verification

The [deployment guide](operations.md) describes the features available in this checkout. These milestones track rollout separately from implementation. The issue numbers below refer to the [project tracker](https://github.com/1112145/open-lms/issues).

| Issues | Implemented | Verification before rollout |
|---|---|---|
| #25, #27 | Isolated SCORM runtime, adaptive video and subtitles | Test the organization's packages and video profiles |
| #41, #43, #44, #49, #50, #54 | Branches, rankings, community, reports, recording and skills | Choose branch hosts, visibility settings and role skills |
| #42 | Live sessions, attendance, Zoom and Teams adapters | Check each provider with an authorized organizer |
| #45, #47 | Scoped read API, signed event delivery and SCIM Users | Verify the target receiver and HR mappings |
| #46 | Custom permission bundles, SAML and LDAP through Keycloak | Test the actual directory and account-linking policy |
| #48 | [Verified integrations](../deploy/standards/README.md) for xAPI, CATAPULT and LTI resource launches | Check the deployment’s LRS, player version and LTI tool. Use 1EdTech’s member suite for certification |
| #51–53 | Reviewed drafts, linked translations and a lesson tutor | Validate the configured model, allowed data and output quality |
| #55 | [Mobile reader](../mobile/README.md) with offline text and queued progress | Test native builds on devices, then sign and distribute |

## Comparison with TalentLMS

### Courses and content

| Feature | Phase | Notes |
|---|---|---|
| Courses, chapters, lessons, categories | 1 | Draft and published versions are separate |
| Lesson editor: text, images, video, audio, files, iFrame | 1 | Built on Tiptap |
| PDF and MP4 uploads | 1 | The browser uploads directly to file storage, not through the backend |
| Completion rules and lesson order | 1 | |
| Word and PowerPoint conversion to PDF for viewing | 2 | Runs in a separate service |
| Adaptive video quality (HLS), subtitles | 2 | Processed in the background with ffmpeg |
| SCORM 1.2 and 2004 | 2 | Uses the `scorm-again` library (MIT licence) |
| Learning paths, prerequisites, time limits | 2 | |
| xAPI, cmi5, LTI 1.3 | 3 | |
| Screen recording in the browser | 3 | |
| Ready-made course library (TalentLibrary) | Not planned | This is licensed content. SCORM packages bought from third parties can be imported |

### Tests and assessment

| Feature | Phase | Notes |
|---|---|---|
| Quizzes: single and multiple choice, true/false, fill in the gap, matching, ordering | 1 | Graded on the server |
| Question bank, shuffling, time limits, attempt limits | 1 | Answers in progress are saved automatically |
| Question import from GIFT, Aiken and Excel | 2 | |
| Assignments submitted as a file or text, graded by an instructor | 2 | |
| Post-course surveys | 2 | |

### Users and permissions

| Feature | Phase | Notes |
|---|---|---|
| Email and password sign-in, password reset | 0 | |
| Roles: administrator, instructor, learner | 0 | |
| User import and export with CSV or Excel | 1 | Errors are previewed before anything is saved |
| Groups and departments | 1 | |
| Line managers see their team's progress | 2 | Equivalent to Group Supervisor |
| SSO with OpenID Connect (Google, Microsoft Entra ID) | 2 | |
| Self-registration, approval, allowed email domains | 2 | |
| SAML 2.0, LDAP, custom roles | 3 | |
| Staff sync from an HR system (SCIM) | 3 | |

### Assignment, certificates and automation

| Feature | Phase | Notes |
|---|---|---|
| Assign courses to people or groups, with due dates | 1 | |
| Email when a course is assigned | 1 | |
| PDF certificates from templates, with a verification code | 2 | |
| Certificate expiry and automatic reassignment | 2 | |
| Reminders before the due date, overdue alerts to managers | 2 | |
| Automation rules, such as "joining group X assigns course Y" | 2 | |

### Reports

| Feature | Phase | Notes |
|---|---|---|
| Progress by course, person and group, with Excel export | 1 | |
| Activity timeline and admin audit log | 1 | |
| Custom reports, scheduled by email | 2 | |
| Analytics dashboard with charts | 3 | |

### Organisation, engagement and interface

| Feature | Phase | Notes |
|---|---|---|
| English and Vietnamese interface that works well on phones | 1 | English is the default. Search ignores Vietnamese diacritics |
| Logo, colours, custom domain | 1 | |
| Announcements and calendar | 2 | |
| Branches with their own branding, users and courses | 3 | The branch column exists from phase 0, which avoids a later data migration |
| Live sessions, attendance, Zoom and Teams integration | 3 | |
| Points, badges, levels, leaderboards | 3 | |
| Discussions, messages, course ratings | 3 | |
| Public REST API and webhooks | 3 | The internal API has OpenAPI documentation from phase 0 |
| iOS and Android apps, offline learning | 4 | Expo reader for text lessons, with encrypted local storage |
| Course sales, payments, coupons | Not planned | Not needed for internal training |

### AI

| Feature | Phase | Notes |
|---|---|---|
| Draft lessons and questions from existing documents, translate courses | 4 | An instructor always reviews before publishing |
| Tutor that answers from course content | 4 | |
| Claude, ChatGPT and Gemini work with courses and progress (MCP) | After 4 | Off by default. See the [guide](mcp.md) |
| Skills framework and course suggestions | 4 | |

## Main risks

- **SCORM** is the hardest part to predict, because packages from different authoring tools behave differently. It should be tried early with the company's real packages.
- **Reports** can slow the system down as data grows. Totals are updated when a learner completes a lesson, and large reports run in the background.
- **Scope:** TalentLMS has been developed for many years. Phase 1 keeps only what is needed to run one real course.

## Open decisions

1. **Product name, before the repository goes public.** "Open LMS" is the name of a [commercial Moodle-based product](https://www.openlms.net/about-us/) owned by Learning Technologies Group. A different name avoids confusion and trademark risk.
2. **Licence, before the repository goes public.** AGPL-3.0 is suggested if anyone offering a modified version as a service should have to share their changes. Apache-2.0 suits unrestricted use.
3. **Number of learners and hosting location, before phase 1.** The plan assumes up to 10,000 learners on one server.
4. **Existing SCORM packages.** Verify launch, resume and completion with representative vendor packages.
