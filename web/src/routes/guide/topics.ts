import type { Me } from '#lib/api.ts';
import { brand } from '#lib/brand.svelte.ts';
import type { Locale } from '#lib/i18n.svelte.ts';
import type { MessageKey } from '#lib/messages.ts';

export const groups = ['account', 'learner', 'instructor', 'manager', 'admin'] as const;
const links = {
  sign_in: '/login',
  sign_up: '/sign-up',
  forgot_password: '/forgot-password',
  my_learning: '/',
  calendar: '/calendar',
  my_certificates: '/certificates',
  mobile_reader: '/device',
  ai_assistants: '/guide/ai',
  courses: '/courses',
  reports: '/reports',
  my_team: '/team',
  users: '/users',
  groups: '/groups',
  reminders: '/settings/reminders',
} as const satisfies Partial<Record<MessageKey, string>>;

type Link = keyof typeof links;
type Article = { title: string; steps: string[]; tip: string };
type Topic = { id: string; group: (typeof groups)[number]; link: Link } & Record<Locale, Article>;

// Articles are public. Only offer shortcuts that are available in the user's navigation.
export function destination(link: Link, me: Me | null) {
  if (link === 'sign_up') return !me && brand.signup ? links[link] : undefined;
  if (link === 'sign_in' || link === 'forgot_password') return me ? undefined : links[link];
  if (link === 'ai_assistants') return brand.assistants ? links[link] : undefined;
  if (!me) return;
  if (link === 'my_team' && !me.has_team) return;
  if (link === 'my_certificates' && !me.has_certificates) return;
  const permissions: Partial<Record<Link, Me['permissions'][number]>> = {
    courses: 'courses.edit', reports: 'courses.edit', groups: 'groups.manage',
    users: 'users.manage', reminders: 'settings.manage',
  };
  const required = permissions[link];
  return required && !me.permissions.includes(required) ? undefined : links[link];
}

// Keep translations in the guide's own route chunk. IDs stay the same in shared links.
export const topics: Topic[] = [
  {
    id: 'sign-in', group: 'account', link: 'sign_in',
    en: {
      title: 'Sign in for the first time',
      steps: [
        'Open the invitation sent to your work email. Follow the link and choose a password of at least 10 characters.',
        'Select “Save password”. On the sign-in page, enter the same email address and your new password.',
        'Select “Sign in”. Your assigned courses appear under “My learning”.',
      ],
      tip: 'If your organization uses single sign-on, choose its sign-in button instead. You can change the language below the sign-in form.',
    },
    vi: {
      title: 'Đăng nhập lần đầu',
      steps: [
        'Mở thư mời trong hộp thư công việc. Theo liên kết trong thư và đặt mật khẩu có ít nhất 10 ký tự.',
        'Chọn “Lưu mật khẩu”. Trên trang đăng nhập, nhập địa chỉ email đã nhận thư mời và mật khẩu vừa tạo.',
        'Chọn “Đăng nhập”. Các khóa học được giao sẽ xuất hiện trong mục “Học tập”.',
      ],
      tip: 'Nếu đơn vị dùng đăng nhập một lần (SSO), hãy chọn nút đăng nhập của đơn vị. Bạn có thể đổi ngôn ngữ bên dưới biểu mẫu đăng nhập.',
    },
  },
  {
    id: 'password', group: 'account', link: 'forgot_password',
    en: {
      title: 'Reset a forgotten password',
      steps: [
        'On the sign-in page, select “Forgot your password?”.',
        'Enter your account email and select “Send link”. Check your inbox and spam folder.',
        'Use the link in the email to set a new password. Save it and sign in again.',
      ],
      tip: 'If the link has expired, request a new one. For an organization account, reset your password with your sign-in provider.',
    },
    vi: {
      title: 'Đặt lại mật khẩu',
      steps: [
        'Trên trang đăng nhập, chọn “Quên mật khẩu?”.',
        'Nhập email của tài khoản và chọn “Gửi liên kết”. Kiểm tra cả hộp thư đến và thư rác.',
        'Mở liên kết trong email để đặt mật khẩu mới. Lưu mật khẩu và đăng nhập lại.',
      ],
      tip: 'Nếu liên kết hết hạn, hãy yêu cầu liên kết mới. Với tài khoản tổ chức, hãy đổi mật khẩu tại dịch vụ đăng nhập của đơn vị.',
    },
  },
  {
    id: 'register', group: 'account', link: 'sign_up',
    en: {
      title: 'Create your own account',
      steps: [
        'On the sign-in page, look for “Create an account”. If this option is missing, ask your administrator for an invitation.',
        'Enter your full name and work email. Check the permitted email domains and select “Continue”.',
        'Open the link sent to your email and set a password. If approval is required, wait for the confirmation email before signing in.',
      ],
      tip: 'Already received an invitation? Use its link to finish setting up your account.',
    },
    vi: {
      title: 'Tự đăng ký tài khoản',
      steps: [
        'Trên trang đăng nhập, tìm mục “Tạo tài khoản”. Nếu không thấy mục này, hãy đề nghị quản trị viên gửi lời mời.',
        'Nhập họ tên và email công việc. Kiểm tra tên miền email được phép rồi chọn “Tiếp tục”.',
        'Mở liên kết gửi tới email để đặt mật khẩu. Nếu tài khoản cần được duyệt, hãy đợi thư xác nhận trước khi đăng nhập.',
      ],
      tip: 'Nếu đã nhận thư mời, bạn chỉ cần dùng liên kết trong thư để hoàn tất việc tạo tài khoản.',
    },
  },
  {
    id: 'language', group: 'account', link: 'my_learning',
    en: {
      title: 'Change the language',
      steps: [
        'Select “English” or “Tiếng Việt” at the top of this guide. The same topic stays open.',
        'On the sign-in page, the language options are below the form. The browser remembers your choice on this device.',
        'After signing in, open the menu under your name. Select a language to save it to your account.',
      ],
      tip: 'This changes the interface and guide. Course material stays in the language your instructor published.',
    },
    vi: {
      title: 'Đổi ngôn ngữ',
      steps: [
        'Chọn “English” hoặc “Tiếng Việt” ở đầu trang hướng dẫn. Chủ đề đang đọc vẫn được giữ nguyên.',
        'Trên trang đăng nhập, các nút đổi ngôn ngữ nằm dưới biểu mẫu. Trình duyệt sẽ ghi nhớ lựa chọn trên thiết bị này.',
        'Sau khi đăng nhập, bấm vào tên bạn để mở trình đơn tài khoản. Chọn ngôn ngữ để lưu vào tài khoản.',
      ],
      tip: 'Lựa chọn này áp dụng cho giao diện và trang hướng dẫn. Nội dung khóa học vẫn dùng ngôn ngữ mà giảng viên đã xuất bản.',
    },
  },
  {
    id: 'courses', group: 'learner', link: 'my_learning',
    en: {
      title: 'Start or resume a course',
      steps: [
        'Open “My learning” and find the course under “My courses” or in a learning path.',
        'Select “Start” for a new course or “Continue” to return to your last lesson.',
        'Finish the lesson and select “Complete and continue”. If the lesson requires a video or recording, play it to the end.',
      ],
      tip: 'A locked course lists its prerequisites. Finish those first. If no course appears, ask your instructor to check your assignment.',
    },
    vi: {
      title: 'Bắt đầu hoặc học tiếp',
      steps: [
        'Mở “Học tập” và tìm khóa học trong “Khóa học của tôi” hoặc trong lộ trình học.',
        'Chọn “Bắt đầu” với khóa học mới hoặc “Học tiếp” để quay lại bài đang học.',
        'Học xong bài rồi chọn “Hoàn thành và học tiếp”. Nếu bài yêu cầu xem video hoặc nghe bản ghi, hãy phát đến cuối.',
      ],
      tip: 'Nếu khóa học bị khóa, hãy hoàn thành các khóa được liệt kê trước. Nếu chưa thấy khóa học nào, hãy nhờ giảng viên kiểm tra việc giao khóa học.',
    },
  },
  {
    id: 'quiz', group: 'learner', link: 'my_learning',
    en: {
      title: 'Take a quiz',
      steps: [
        'Open the quiz lesson. Check the passing score, time limit and remaining attempts before selecting “Start the quiz”.',
        'Answer the questions and check that your answers have been saved. Keep an eye on the timer during a timed quiz.',
        'Review any unanswered questions and select “Submit answers”. Check your score and whether you passed.',
      ],
      tip: 'If you need another attempt and none are left, contact your instructor.',
    },
    vi: {
      title: 'Làm bài kiểm tra',
      steps: [
        'Mở bài kiểm tra. Xem điểm cần đạt, thời gian và số lần còn lại trước khi chọn “Bắt đầu làm bài”.',
        'Trả lời câu hỏi và kiểm tra thông báo đã lưu câu trả lời. Theo dõi đồng hồ nếu bài có giới hạn thời gian.',
        'Kiểm tra các câu còn bỏ trống rồi chọn “Nộp bài”. Xem điểm và kết quả đạt hoặc chưa đạt.',
      ],
      tip: 'Nếu đã hết lượt và cần làm lại, hãy liên hệ giảng viên.',
    },
  },
  {
    id: 'assignments', group: 'learner', link: 'my_learning',
    en: {
      title: 'Hand in an assignment',
      steps: [
        'Open the assignment in your course and read the instructions.',
        'Type your answer or attach the requested files. Wait for the uploads to finish, then select “Hand in”.',
        'Check the submission time. Reopen the assignment after grading to read your score and feedback.',
      ],
      tip: 'While the assignment is waiting for a grade, you can select “Change my work” and hand it in again.',
    },
    vi: {
      title: 'Nộp bài tập',
      steps: [
        'Mở bài tập trong khóa học và đọc yêu cầu của giảng viên.',
        'Nhập câu trả lời hoặc đính kèm tệp theo yêu cầu. Chờ tải tệp xong rồi chọn “Nộp bài”.',
        'Kiểm tra thời gian đã nộp. Sau khi giảng viên chấm, mở lại bài tập để xem điểm và nhận xét.',
      ],
      tip: 'Khi bài đang chờ chấm, bạn có thể chọn “Sửa bài nộp” rồi nộp lại.',
    },
  },
  {
    id: 'calendar', group: 'learner', link: 'calendar',
    en: {
      title: 'Check your deadlines',
      steps: [
        'In “My learning”, select “Calendar”. Use the arrows to change months.',
        'Find a due date or an expiring certificate. Select the entry to open the related course or certificate.',
        'Choose “Today” to return to the current month.',
      ],
      tip: 'On a phone, the calendar lists only dates with entries. A course without a due date is still available under “My courses”.',
    },
    vi: {
      title: 'Xem hạn hoàn thành',
      steps: [
        'Trong “Học tập”, chọn “Lịch”. Dùng các nút mũi tên để chuyển tháng.',
        'Tìm hạn hoàn thành hoặc ngày hết hạn chứng chỉ. Chọn mục tương ứng để mở khóa học hoặc chứng chỉ.',
        'Chọn “Hôm nay” để quay lại tháng hiện tại.',
      ],
      tip: 'Trên điện thoại, lịch chỉ liệt kê các ngày có nội dung. Khóa học không có hạn vẫn nằm trong “Khóa học của tôi”.',
    },
  },
  {
    id: 'certificates', group: 'learner', link: 'my_certificates',
    en: {
      title: 'Download a certificate',
      steps: [
        'Complete a course that awards a certificate. Check that all required work has been graded.',
        'Open your account menu and select “My certificates”. Find the course and check the issue and expiry dates.',
        'Select “Certificate” to open the PDF in a new tab. Use the PDF viewer to download or print it.',
      ],
      tip: 'The menu link appears after your first certificate is issued. You can also open the certificate from the completed course.',
    },
    vi: {
      title: 'Tải chứng chỉ',
      steps: [
        'Hoàn thành khóa học có cấp chứng chỉ. Kiểm tra xem các bài tập bắt buộc đã được chấm chưa.',
        'Mở trình đơn tài khoản và chọn “Chứng chỉ của tôi”. Tìm khóa học và kiểm tra ngày cấp, ngày hết hạn nếu có.',
        'Chọn “Chứng chỉ” để mở tệp PDF trong thẻ mới. Dùng trình xem PDF để tải xuống hoặc in.',
      ],
      tip: 'Mục này xuất hiện sau khi bạn được cấp chứng chỉ đầu tiên. Bạn cũng có thể mở chứng chỉ từ khóa học đã hoàn thành.',
    },
  },
  {
    id: 'offline', group: 'learner', link: 'mobile_reader',
    en: {
      title: 'Read lessons offline',
      steps: [
        'If you have the mobile reader, open your account menu on the web. Select “Offline reader” and then “Create pairing code”.',
        'Enter the HTTPS address and code in the reader. Select a course while online to download its unlocked text lessons.',
        'Read a lesson and mark it complete. When you reconnect, open the reader and check that the pending count clears.',
      ],
      tip: 'Keep the code private. A new code replaces the previous one. Sync pending work before erasing device data. Videos and quizzes require the web app.',
    },
    vi: {
      title: 'Đọc bài ngoại tuyến',
      steps: [
        'Nếu đã có ứng dụng đọc bài trên điện thoại, mở trình đơn tài khoản trên web. Chọn “Đọc ngoại tuyến” rồi “Tạo mã kết nối”.',
        'Nhập địa chỉ HTTPS và mã vào ứng dụng. Khi đang có mạng, chọn một khóa học để tải các bài văn bản đã mở khóa.',
        'Đọc bài và chọn “Đánh dấu đã đọc”. Khi có mạng trở lại, mở ứng dụng và kiểm tra xem còn bài chờ đồng bộ không.',
      ],
      tip: 'Giữ riêng mã kết nối. Mã mới sẽ thay thế mã cũ. Hãy đồng bộ trước khi xóa dữ liệu trên máy. Video và bài kiểm tra cần mở trên web.',
    },
  },
  {
    id: 'assistants', group: 'learner', link: 'ai_assistants',
    en: {
      title: 'Ask Claude, ChatGPT or Gemini about your courses',
      steps: [
        'Open your account menu and select “AI assistants”. If it is missing, your organization has not turned this on.',
        'Copy the address and add it in your assistant. The guide has the steps for each of them.',
        'Sign in when this site opens, check what the assistant may do and select “Allow”.',
      ],
      tip: 'The assistant sees only what you may see. It cannot complete lessons or take quizzes for you.',
    },
    vi: {
      title: 'Hỏi Claude, ChatGPT hoặc Gemini về khóa học',
      steps: [
        'Mở trình đơn tài khoản và chọn “Trợ lý AI”. Nếu không thấy mục này, đơn vị của bạn chưa bật tính năng.',
        'Sao chép địa chỉ và thêm vào trợ lý bạn dùng. Trang hướng dẫn có các bước cho từng trợ lý.',
        'Khi trang này mở ra, hãy đăng nhập, xem trợ lý được làm gì rồi chọn “Cho phép”.',
      ],
      tip: 'Trợ lý chỉ thấy những gì bạn được xem. Trợ lý không thể hoàn thành bài hay làm bài kiểm tra thay bạn.',
    },
  },
  {
    id: 'publish', group: 'instructor', link: 'courses',
    en: {
      title: 'Create and publish a course',
      steps: [
        'Open “Courses”, select “New course”, enter a title and select “Create”.',
        'Select “Add chapter”. Name the chapter, then select “Add lesson”. Choose a type, enter a title and save the lesson content.',
        'Check the lesson order and requirements in “Details”. Select “Publish” to make the course available for assignment.',
      ],
      tip: 'After editing a published course, select “Publish changes” when the new version is ready for learners.',
    },
    vi: {
      title: 'Tạo và xuất bản khóa học',
      steps: [
        'Mở “Khóa học”, chọn “Tạo khóa học”, nhập tên rồi chọn “Tạo”.',
        'Chọn “Thêm chương”. Đặt tên chương rồi chọn “Thêm bài học”. Chọn loại bài, nhập tên và lưu nội dung bài học.',
        'Kiểm tra thứ tự bài học và yêu cầu trong mục “Thông tin”. Chọn “Xuất bản” để có thể giao khóa học.',
      ],
      tip: 'Sau khi sửa khóa học đã xuất bản, chọn “Xuất bản thay đổi” khi bản mới đã sẵn sàng cho học viên.',
    },
  },
  {
    id: 'open-vod', group: 'instructor', link: 'courses',
    en: {
      title: 'Add a video from Open VOD',
      steps: [
        'In Open VOD, open the video and copy its embed code.',
        'In your course, select “Add lesson” and choose the type “Embedded page”. Open the lesson and paste the code into “Page address or embed code”.',
        'Select “Save”. Check that the video plays below the field, then publish the course.',
      ],
      tip: 'Leave {token} in the code as it is. Each learner automatically gets their own access when they open the lesson. If the site is not connected to Open VOD, ask your administrator.',
    },
    vi: {
      title: 'Thêm video từ Open VOD',
      steps: [
        'Trong Open VOD, mở video và sao chép mã nhúng.',
        'Trong khóa học, chọn “Thêm bài học” và chọn loại “Nhúng trang web”. Mở bài học rồi dán mã vào ô “Địa chỉ trang hoặc mã nhúng”.',
        'Chọn “Lưu”. Kiểm tra video phát được ở bên dưới ô này, rồi xuất bản khóa học.',
      ],
      tip: 'Giữ nguyên {token} trong mã. Mỗi học viên tự động có quyền xem riêng khi mở bài học. Nếu trang chưa được kết nối với Open VOD, hãy hỏi quản trị viên.',
    },
  },
  {
    id: 'assign', group: 'instructor', link: 'courses',
    en: {
      title: 'Assign a course',
      steps: [
        'Open a published course. Under “Learners”, select “Assign”.',
        'Search by name or email. Select the people or groups who need the course.',
        'Set a due date if needed, select “Assign” and check the learner list.',
      ],
      tip: 'If you leave the due date blank, the course may still have a default number of days to complete it.',
    },
    vi: {
      title: 'Giao khóa học',
      steps: [
        'Mở khóa học đã xuất bản. Trong mục “Học viên”, chọn “Giao khóa học”.',
        'Tìm theo tên hoặc email. Chọn từng người hoặc nhóm cần học.',
        'Đặt hạn hoàn thành nếu cần, chọn “Giao khóa học” rồi kiểm tra danh sách học viên.',
      ],
      tip: 'Nếu bạn để trống ngày hết hạn, khóa học vẫn có thể áp dụng số ngày hoàn thành mặc định.',
    },
  },
  {
    id: 'grading', group: 'instructor', link: 'courses',
    en: {
      title: 'Grade submissions',
      steps: [
        'Open the course, select “Submissions” and go to “To grade”.',
        'Select a learner’s name. Read the answer and open any attached files.',
        'Enter a percentage score and feedback. Check the passing threshold, then select “Save grade”.',
      ],
      tip: 'A passing grade is final. If the score is below the threshold, the learner can submit another attempt.',
    },
    vi: {
      title: 'Chấm bài tập',
      steps: [
        'Mở khóa học, chọn “Bài nộp” rồi vào “Chờ chấm”.',
        'Chọn tên học viên. Đọc câu trả lời và mở các tệp đính kèm nếu có.',
        'Nhập điểm theo phần trăm và nhận xét. Kiểm tra ngưỡng đạt rồi chọn “Lưu điểm”.',
      ],
      tip: 'Bạn không thể sửa điểm đã đạt sau khi lưu. Nếu điểm dưới ngưỡng đạt, học viên có thể nộp lại.',
    },
  },
  {
    id: 'reports', group: 'instructor', link: 'reports',
    en: {
      title: 'Export progress reports',
      steps: [
        'Open “Reports” and choose courses or learning paths.',
        'Find the item you need. Compare the number of completions with the number of people assigned.',
        'Select “Excel” on a row for its details, or “Export to Excel” to download the full report.',
      ],
      tip: 'The courses and report tabs you see depend on your permissions. Administrators can also review progress by person or group.',
    },
    vi: {
      title: 'Xuất báo cáo tiến độ',
      steps: [
        'Mở “Báo cáo” và chọn khóa học hoặc lộ trình học.',
        'Tìm nội dung cần xem. So sánh số người đã hoàn thành với số người được giao.',
        'Chọn “Excel” trên một dòng để xem chi tiết hoặc “Xuất Excel” để tải toàn bộ báo cáo.',
      ],
      tip: 'Các khóa học và mục báo cáo hiển thị tùy theo quyền của bạn. Quản trị viên còn có thể xem tiến độ theo người hoặc nhóm.',
    },
  },
  {
    id: 'team', group: 'manager', link: 'my_team',
    en: {
      title: 'Follow team progress',
      steps: [
        'Open “My team” to see the people who report to you.',
        'Select a name to see assigned courses, learning paths and due dates.',
        'Check whether overdue work needs action or a submission is waiting for a grade. Return to the team list to export it to Excel.',
      ],
      tip: 'If someone is missing, ask an administrator to check the manager assigned to their account.',
    },
    vi: {
      title: 'Theo dõi tiến độ của đội',
      steps: [
        'Mở “Đội của tôi” để xem những người báo cáo cho bạn.',
        'Chọn một người để xem khóa học, lộ trình được giao và hạn hoàn thành.',
        'Kiểm tra bài nào quá hạn, bài nào đã nộp và đang chờ chấm. Quay lại danh sách của đội để xuất Excel.',
      ],
      tip: 'Nếu thiếu một thành viên, hãy nhờ quản trị viên kiểm tra người quản lý trên tài khoản của họ.',
    },
  },
  {
    id: 'invite', group: 'admin', link: 'users',
    en: {
      title: 'Invite new users',
      steps: [
        'Open “Users” and select “Add user”. Enter the person’s name and work email.',
        'Choose their role and the email language. Add their manager if needed.',
        'Check the email address and select “Send invitation”. The recipient uses the email link to choose a password.',
      ],
      tip: 'To add several people at once, select “Import” and choose an Excel or CSV file. Review the preview and fix errors before importing.',
    },
    vi: {
      title: 'Mời người dùng mới',
      steps: [
        'Mở “Người dùng”, chọn “Thêm người dùng”. Nhập họ tên và email công việc.',
        'Chọn vai trò và ngôn ngữ email. Thêm người quản lý nếu cần.',
        'Kiểm tra lại email rồi chọn “Gửi lời mời”. Người nhận dùng liên kết trong thư để đặt mật khẩu.',
      ],
      tip: 'Để thêm nhiều người, chọn “Nhập từ tệp” và mở tệp Excel hoặc CSV. Xem trước dữ liệu và sửa lỗi trước khi xác nhận nhập.',
    },
  },
  {
    id: 'groups', group: 'admin', link: 'groups',
    en: {
      title: 'Manage group members',
      steps: [
        'Open “Groups”. Select an existing group or choose “New group” and give it a name.',
        'Select “Add people”. Find and select each person by name or email.',
        'Choose “Save” and check the list under “Members”.',
      ],
      tip: 'New members also receive the courses already assigned to the group. Review those courses before adding people.',
    },
    vi: {
      title: 'Quản lý thành viên nhóm',
      steps: [
        'Mở “Nhóm”. Chọn nhóm có sẵn hoặc chọn “Tạo nhóm” và đặt tên.',
        'Chọn “Thêm người”. Tìm và chọn từng người theo tên hoặc email.',
        'Chọn “Lưu” rồi kiểm tra danh sách trong mục “Thành viên”.',
      ],
      tip: 'Thành viên mới cũng nhận các khóa học đã giao cho nhóm. Hãy kiểm tra những khóa học đó trước khi thêm người.',
    },
  },
  {
    id: 'reminders', group: 'admin', link: 'reminders',
    en: {
      title: 'Set up email reminders',
      steps: [
        'Open “Settings” and select “Reminders”.',
        'Choose when learners should receive a reminder before the due date.',
        'Set how often to email learners and managers about overdue courses. Check the time zone and select “Save”.',
      ],
      tip: 'Reminders depend on course due dates. If messages do not arrive, ask the system operator to check email delivery and the background worker.',
    },
    vi: {
      title: 'Thiết lập email nhắc hạn',
      steps: [
        'Mở “Cài đặt” và chọn “Nhắc hạn”.',
        'Chọn các thời điểm nhắc học viên trước hạn hoàn thành.',
        'Đặt tần suất gửi email báo quá hạn cho học viên và người quản lý. Kiểm tra múi giờ rồi chọn “Lưu”.',
      ],
      tip: 'Lời nhắc dựa trên hạn hoàn thành khóa học. Nếu không nhận được thư, hãy nhờ người vận hành kiểm tra dịch vụ gửi email và tiến trình chạy nền.',
    },
  },
];
