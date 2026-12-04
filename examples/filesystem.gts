let message = "ditulis oleh geats";
writeFile("output/message.txt", message);

if exists("output/message.txt") {
    print(readFile("output/message.txt"));
}
