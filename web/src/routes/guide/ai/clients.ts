import type { Assistant } from '#lib/assistants.ts';
import type { Locale } from '#lib/i18n.svelte.ts';

/** In every text, {site} is the name of this site. */
type Step = { text: string; link?: { href: string; label: string }; copy?: string };
type Client = { steps: Step[]; notes: string[] };

/** A page of Claude in which the name and the address are already filled in. */
export function claudeLink(name: string, url: string): string {
  return `https://claude.ai/customize/connectors?${new URLSearchParams({ modal: 'add-custom-connector', connectorName: name, connectorUrl: url })}`;
}

export function clients(name: string, url: string): Record<Assistant, Record<Locale, Client>> {
  const claude = claudeLink(name, url);
  const chatgpt = 'https://chatgpt.com/plugins';
  const gemini = 'https://gemini.google.com/';
  return {
    claude: {
      en: {
        steps: [
          { text: 'Open Claude in the browser with the button below. The name and the address are already filled in. To do it by hand, open “Customize”, then “Connectors”, select “Add” and “Add custom connector”, and paste the address.', link: { href: claude, label: 'Add to Claude' } },
          { text: 'Select “Continue”. Keep the options marked “Detected” and select “Add”.' },
          { text: 'Select “Connect”. {site} opens. Sign in, check what Claude may do and select “Allow”.' },
          { text: 'In a chat, select “+”, then “Connectors”, and turn on {site}. Then ask your question.' },
        ],
        notes: [
          'A connection made in the browser also works in the Claude apps for computers and phones.',
          'With a free account you can add one connector of your own.',
          'With a Team or Enterprise plan, an owner first adds the address under “Organization settings”, “Connectors”. After that, everyone selects “Connect” under “Customize”, “Connectors”.',
        ],
      },
      vi: {
        steps: [
          { text: 'Mở Claude trên trình duyệt bằng nút bên dưới. Tên và địa chỉ đã được điền sẵn. Nếu muốn tự làm, mở “Customize”, chọn “Connectors”, chọn “Add” rồi “Add custom connector” và dán địa chỉ.', link: { href: claude, label: 'Thêm vào Claude' } },
          { text: 'Chọn “Continue”. Giữ nguyên các lựa chọn có chữ “Detected” rồi chọn “Add”.' },
          { text: 'Chọn “Connect”. {site} sẽ mở ra. Hãy đăng nhập, xem Claude được làm gì rồi chọn “Cho phép”.' },
          { text: 'Trong một cuộc trò chuyện, chọn “+”, chọn “Connectors” và bật {site}. Sau đó đặt câu hỏi.' },
        ],
        notes: [
          'Kết nối trên trình duyệt xong thì dùng được cả trong ứng dụng Claude trên máy tính và điện thoại.',
          'Tài khoản miễn phí thêm được một kết nối riêng.',
          'Với gói Team hoặc Enterprise, chủ sở hữu phải thêm địa chỉ trước trong “Organization settings”, mục “Connectors”. Sau đó mỗi người vào “Customize”, “Connectors” và chọn “Connect”.',
        ],
      },
    },
    chatgpt: {
      en: {
        steps: [
          { text: 'Open the plugins page of ChatGPT in the browser. Select the plus button, then “Add custom MCP server”.', link: { href: chatgpt, label: 'Open ChatGPT' } },
          { text: 'Enter {site} as the name and a short description. Under “Connection”, choose “Server URL” and paste the address.' },
          { text: 'Choose “OAuth” for the authentication. Select “I understand and want to continue”, then “Create as a plugin”.' },
          { text: 'Install the new plugin. {site} opens. Sign in, check what ChatGPT may do and select “Allow”.' },
          { text: 'In a chat, type @ and choose {site}. Then ask your question.' },
        ],
        notes: [
          'ChatGPT asks you before it changes anything on this site.',
          'If “Add custom MCP server” is missing, your plan or your workspace does not allow it. In a workspace, an administrator adds the address in the admin console under “Plugins”, “Add”, “Create MCP plugin”.',
          'If ChatGPT does not know what it can do here after a change of the settings, open the plugin and select “Refresh”.',
        ],
      },
      vi: {
        steps: [
          { text: 'Mở trang plugin của ChatGPT trên trình duyệt. Chọn nút dấu cộng, rồi “Add custom MCP server”.', link: { href: chatgpt, label: 'Mở ChatGPT' } },
          { text: 'Nhập tên là {site} và một mô tả ngắn. Ở mục “Connection”, chọn “Server URL” và dán địa chỉ.' },
          { text: 'Chọn “OAuth” cho phần xác thực. Chọn “I understand and want to continue”, rồi “Create as a plugin”.' },
          { text: 'Cài plugin vừa tạo. {site} sẽ mở ra. Hãy đăng nhập, xem ChatGPT được làm gì rồi chọn “Cho phép”.' },
          { text: 'Trong một cuộc trò chuyện, gõ @ và chọn {site}. Sau đó đặt câu hỏi.' },
        ],
        notes: [
          'ChatGPT sẽ hỏi bạn trước khi thay đổi bất cứ điều gì trên trang này.',
          'Nếu không thấy “Add custom MCP server”, gói dịch vụ hoặc không gian làm việc của bạn không cho phép. Trong không gian làm việc, quản trị viên thêm địa chỉ ở trang quản trị, mục “Plugins”, “Add”, “Create MCP plugin”.',
          'Nếu ChatGPT chưa biết các chức năng mới sau khi cài đặt thay đổi, mở plugin và chọn “Refresh”.',
        ],
      },
    },
    gemini: {
      en: {
        steps: [
          { text: 'Open Gemini in the browser on a computer. Select “Customize”, then “Connectors” and “+ Custom”. In the older layout, open “Settings”, “Connected Apps” and select “Add a custom app”.', link: { href: gemini, label: 'Open Gemini' } },
          { text: 'Paste the address as “MCP Server URL”. Leave the additional settings closed. Select “Next” and accept the notice.' },
          { text: 'Select “Connect”. {site} opens. Sign in, check what Gemini may do and select “Allow”. Do this within 15 minutes.' },
          { text: 'Go back to the page of Gemini and select “Connect” again. Without this step, Gemini does not save the connection.' },
          { text: 'In a chat, type @ and choose {site}. Then ask your question.' },
        ],
        notes: [
          'Google offers this for personal accounts, not for those of a company or school. The person has to be 18 or older. Officially it is available only in the United States and in English for now, but some accounts elsewhere have it too.',
          'If “+ Custom” is missing, your account does not have it yet. Use Claude or ChatGPT in the meantime.',
          'You can add it only in the browser.',
        ],
      },
      vi: {
        steps: [
          { text: 'Mở Gemini trên trình duyệt của máy tính. Chọn “Customize”, rồi “Connectors” và “+ Custom”. Với giao diện cũ, mở “Settings”, “Connected Apps” và chọn “Add a custom app”.', link: { href: gemini, label: 'Mở Gemini' } },
          { text: 'Dán địa chỉ vào ô “MCP Server URL”. Không cần mở phần cài đặt bổ sung. Chọn “Next” và chấp nhận thông báo.' },
          { text: 'Chọn “Connect”. {site} sẽ mở ra. Hãy đăng nhập, xem Gemini được làm gì rồi chọn “Cho phép”. Cần làm xong trong 15 phút.' },
          { text: 'Quay lại trang Gemini và chọn “Connect” lần nữa. Nếu bỏ qua bước này, Gemini sẽ không lưu kết nối.' },
          { text: 'Trong một cuộc trò chuyện, gõ @ và chọn {site}. Sau đó đặt câu hỏi.' },
        ],
        notes: [
          'Google chỉ mở tính năng này cho tài khoản cá nhân, không cho tài khoản công ty hay trường học. Người dùng phải từ 18 tuổi. Theo công bố, hiện chỉ có ở Mỹ và bằng tiếng Anh, nhưng một số tài khoản ở nơi khác cũng đã có.',
          'Nếu không thấy “+ Custom”, tài khoản của bạn chưa có tính năng này. Trong lúc chờ, hãy dùng Claude hoặc ChatGPT.',
          'Chỉ thêm được trên trình duyệt.',
        ],
      },
    },
    computer: {
      en: {
        steps: [
          { text: 'Claude Code: run this command in a terminal. Then start Claude Code, enter /mcp, choose open-lms and sign in.', copy: `claude mcp add --transport http open-lms ${url}` },
          { text: 'Gemini CLI: run this command. Then start Gemini CLI and enter /mcp auth open-lms.', copy: `gemini mcp add --transport http open-lms ${url}` },
          { text: 'Other apps, such as an editor: add a remote MCP server with the address above, and choose OAuth if the app asks. No key or client ID is needed.' },
          { text: '{site} opens in the browser. Sign in, check what the app may do and select “Allow”.' },
        ],
        notes: ['Allow this only right after you have started it yourself. This site cannot tell which app on your computer is asking.'],
      },
      vi: {
        steps: [
          { text: 'Claude Code: chạy lệnh này trong cửa sổ dòng lệnh. Sau đó mở Claude Code, gõ /mcp, chọn open-lms và đăng nhập.', copy: `claude mcp add --transport http open-lms ${url}` },
          { text: 'Gemini CLI: chạy lệnh này. Sau đó mở Gemini CLI và gõ /mcp auth open-lms.', copy: `gemini mcp add --transport http open-lms ${url}` },
          { text: 'Ứng dụng khác, như trình soạn mã: thêm một máy chủ MCP từ xa với địa chỉ ở trên, chọn OAuth nếu được hỏi. Không cần khóa hay client ID.' },
          { text: '{site} sẽ mở trên trình duyệt. Hãy đăng nhập, xem ứng dụng được làm gì rồi chọn “Cho phép”.' },
        ],
        notes: ['Chỉ cho phép ngay sau khi chính bạn vừa bắt đầu kết nối. Trang này không biết ứng dụng nào trên máy tính đang yêu cầu.'],
      },
    },
  };
}

export const texts = {
  en: {
    title: 'Connect an AI assistant',
    intro: 'Ask Claude, ChatGPT or Gemini about your courses. The assistant uses your account and sees only what you may see here.',
    address: 'Address of this site for assistants',
    off: 'Your organization has not turned on AI assistants. An administrator can do it under Settings, “AI assistants”.',
    none: 'Your organization has not turned on this one. An administrator can do it under Settings, “AI assistants”.',
    choose: 'Which assistant do you use?',
    labels: 'The names of the buttons above are those of the English version of the assistant.',
    good_to_know: 'Good to know',
    command: 'Command',
    ask: 'What you can ask',
    learner: ['Which of my courses are due this month?', 'Explain the lesson about ladders in simple words.', 'Make ten practice questions from my safety course.'],
    team: ['Who in my team is overdue?'],
    editor: ['Write a draft of a course about fire safety with five lessons and a quiz.', 'Assign the onboarding course to the sales group, due on the last day of the month.', 'Which of my courses has the most people overdue?'],
    limits: 'Assistants can make mistakes, so check important answers in the lesson itself. They cannot complete lessons, take quizzes or hand in work for you. What an assistant reads is sent to the company behind it.',
    trouble: 'If it does not work',
    problems: [
      { q: 'The assistant cannot reach the address', a: 'Copy the address again. It ends with /mcp. If it still fails, tell your administrator. The network may be blocking the servers of the assistant.' },
      { q: 'This site says that the assistant is turned off or unknown', a: 'An administrator chooses the assistants under Settings, “AI assistants”.' },
      { q: 'The assistant says that it may only read', a: 'Disconnect it under “AI assistants” on this site, then connect it again and tick “Let it make changes too”. This choice appears only if you can edit courses and your organization allows it.' },
      { q: 'The connection has stopped working', a: 'It ends when you change your password, when you disconnect it, or after 90 days without use. Connect it again in the assistant.' },
      { q: 'The assistant cannot open a lesson', a: 'Some lessons open only after the ones before them. The assistant can read a video only if it has subtitles, and it cannot read inside attached files.' },
    ],
    manage: 'See and remove your connections',
  },
  vi: {
    title: 'Kết nối trợ lý AI',
    intro: 'Hỏi Claude, ChatGPT hoặc Gemini về khóa học của bạn. Trợ lý dùng tài khoản của bạn và chỉ thấy những gì bạn được xem ở đây.',
    address: 'Địa chỉ của trang này dành cho trợ lý',
    off: 'Đơn vị của bạn chưa bật trợ lý AI. Quản trị viên có thể bật trong Cài đặt, mục “Trợ lý AI”.',
    none: 'Đơn vị của bạn chưa bật trợ lý này. Quản trị viên có thể bật trong Cài đặt, mục “Trợ lý AI”.',
    choose: 'Bạn dùng trợ lý nào?',
    labels: 'Tên các nút ở trên theo giao diện tiếng Anh của trợ lý.',
    good_to_know: 'Nên biết',
    command: 'Lệnh',
    ask: 'Bạn có thể hỏi gì',
    learner: ['Tháng này tôi có khóa học nào đến hạn?', 'Giải thích bài về thang thật dễ hiểu.', 'Soạn mười câu hỏi ôn tập từ khóa an toàn của tôi.'],
    team: ['Trong đội của tôi ai đang quá hạn?'],
    editor: ['Soạn bản nháp khóa học phòng cháy với năm bài và một bài kiểm tra.', 'Giao khóa hội nhập cho nhóm kinh doanh, hạn là ngày cuối tháng.', 'Khóa nào của tôi có nhiều người quá hạn nhất?'],
    limits: 'Trợ lý có thể sai, nên hãy đối chiếu câu trả lời quan trọng với chính bài học. Trợ lý không thể hoàn thành bài, làm bài kiểm tra hay nộp bài thay bạn. Nội dung trợ lý đọc được sẽ gửi tới công ty cung cấp trợ lý.',
    trouble: 'Nếu chưa dùng được',
    problems: [
      { q: 'Trợ lý không truy cập được địa chỉ', a: 'Hãy sao chép lại địa chỉ. Địa chỉ có đuôi /mcp. Nếu vẫn lỗi, hãy báo quản trị viên. Có thể mạng đang chặn máy chủ của trợ lý.' },
      { q: 'Trang này báo trợ lý đang tắt hoặc không rõ', a: 'Quản trị viên chọn các trợ lý được dùng trong Cài đặt, mục “Trợ lý AI”.' },
      { q: 'Trợ lý báo chỉ được xem', a: 'Ngắt kết nối trong mục “Trợ lý AI” của trang này, rồi kết nối lại và đánh dấu “Cho phép cả thay đổi”. Lựa chọn này chỉ hiện khi bạn được sửa khóa học và đơn vị cho phép.' },
      { q: 'Kết nối không còn hoạt động', a: 'Kết nối hết hiệu lực khi bạn đổi mật khẩu, tự ngắt, hoặc không dùng trong 90 ngày. Hãy kết nối lại từ trợ lý.' },
      { q: 'Trợ lý không mở được bài học', a: 'Có bài chỉ mở sau khi xong các bài trước. Trợ lý chỉ đọc được video có phụ đề, và không đọc được nội dung trong tệp đính kèm.' },
    ],
    manage: 'Xem và gỡ các kết nối',
  },
};
